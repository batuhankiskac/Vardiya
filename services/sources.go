package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/youthall"
)

// EventCollectProgress carries model.FetchProgress while a fetch runs.
const EventCollectProgress = "collect:progress"

// SourceService serves the Sources screen and starts fetches. Fetches run in
// the background on the service's lifetime context (cancelled at shutdown);
// the UI follows them through EventCollectProgress.
type SourceService struct {
	addMu     sync.Mutex // a double click must not add a company twice
	store     *store.Store
	collector *collect.Collector
	youthall  *youthall.Crawler
	// Emit publishes progress snapshots (set by main; nil in tests).
	Emit func(model.FetchProgress)
	// AfterRun is called after every fetch run with the time it started, so
	// the pipeline can auto-extract new jobs.
	AfterRun func(since string)
	// Notify shows a native notification for a newly seen watched-company
	// job (set by main; nil when native notifications are unavailable). Key is
	// the dedup key recorded in the store after a successful send.
	Notify func(key, title, body string) error

	ytRunning atomic.Bool

	// Declared lists the declarative (YAML) sources found at startup (set by
	// main; nil in tests). Changes to the files apply after a restart.
	Declared *sources.DeclCatalog

	// Profile loads the user profile (set by main; nil in tests). It drives
	// profile-derived platform queries, the tech pack defaults and the
	// student-only Youthall pass.
	Profile func() (*profile.Profile, error)

	// refresh overrides the fetch-all + Youthall pass in tests.
	refresh func(context.Context) error

	// Quiet reports the user's quiet hours (set by main; nil = none).
	Quiet func() bool

	mu        sync.Mutex
	ctx       context.Context
	fetch     chan struct{}       // open while a collector run is active, nil otherwise (mu)
	asked     map[string][]string // slug -> queries of its last fetch that worked (mu)
	waiting   []string            // slugs to fetch when the active run ends (mu)
	watchMu   sync.Mutex
	watchRuns int // fetch runs whose jobs are not announced yet (watchMu)
}

// settingWatchSince holds the start (model.TimeFormat) of the earliest fetch run
// whose watchlist notifications are not all sent ("" = none), so that quitting,
// a failed send and quiet hours only delay them.
const settingWatchSince = "watch.pending_since"

// watchRetryEvery is how often late watchlist notifications are tried again.
const watchRetryEvery = 5 * time.Minute

// watchNoticeFor is how long a new posting of a watched employer is still announced.
const watchNoticeFor = 14 * 24 * time.Hour

// NewSourceService binds the service to a store and collector.
func NewSourceService(st *store.Store, c *collect.Collector, yt *youthall.Crawler) *SourceService {
	s := &SourceService{store: st, collector: c, youthall: yt, ctx: context.Background()}
	if c != nil {
		c.Adjust, c.Fetched = s.adjustCompany, s.fetchedCompany
	}
	return s
}

func (s *SourceService) runScheduledRefresh(ctx context.Context) error {
	if s.refresh != nil {
		return s.refresh(ctx)
	}
	return scheduleRefresh(ctx, refreshHooks{
		fetchAll:      s.StartFullFetch,
		activeFetch:   s.activeFetch,
		fetchYouthall: s.scheduledYouthall,
	})
}

// ServiceStartup keeps the app lifetime context and, on a fresh database or
// when the first full fetch never ended, starts one so the inbox is not empty
// on first launch.
func (s *SourceService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	s.initPackSeeding(ctx)
	if err := s.ApplyPackDefaults(ctx); err != nil {
		slog.Warn("pack defaults", "err", err)
	}
	s.startScheduler(ctx)
	go func() {
		t := time.NewTicker(watchRetryEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.retryWatched(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
	if st, err := s.store.Stats(ctx); err == nil && (st.Jobs == 0 || s.neverRefreshed(ctx)) {
		go func() { _ = s.runScheduledRefresh(ctx) }()
	}
	return nil
}

// neverRefreshed reports a scheduled refresh without a last full run to count
// from: the first one was cut short, and with the app started every day the
// interval would never end.
func (s *SourceService) neverRefreshed(ctx context.Context) bool {
	h, err := s.AutoRefreshHours(ctx)
	if err != nil || h == 0 {
		return false
	}
	_, err = s.store.GetSetting(ctx, settingLastFullFetch)
	return errors.Is(err, store.ErrNoSetting)
}

func (s *SourceService) lifetime() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// ListSources returns every curated company with job counts and fetch health.
// Company.Pack ("tech" = Teknoloji paketi) is filled from companies.yaml so
// the UI can group those sources.
func (s *SourceService) ListSources(ctx context.Context) ([]model.SourceStatus, error) {
	list, err := s.store.SourceStatuses(ctx)
	if err != nil {
		return nil, err
	}
	packs, notes := s.packs(), englishNotes()
	for i := range list {
		list[i].Company.Pack = packs[list[i].Company.Slug]
		list[i].Company.NoteEN = notes[list[i].Company.Note]
		if e, ok := s.Declared.Lookup(list[i].Company.Slug); ok {
			list[i].Company.Custom = e.Origin
		}
	}
	return list, nil
}

// scheduledYouthall is the post-fetch Youthall pass of scheduled refreshes:
// Youthall lists student and early-career postings only, so it is skipped
// for other career stages. A manual FetchYouthall always works.
func (s *SourceService) scheduledYouthall() error {
	if !studentMode(s.loadProfile()) {
		return nil
	}
	return s.FetchYouthall()
}

// Progress returns the state of the current or last fetch run.
func (s *SourceService) Progress() model.FetchProgress {
	return s.collector.Progress()
}

// Watchlist returns the watched employers with their current open job counts.
func (s *SourceService) Watchlist(ctx context.Context) ([]model.WatchedCompany, error) {
	return s.store.ListWatchedCompanies(ctx)
}

// WatchCompany adds an employer to the watchlist (or updates its name).
func (s *SourceService) WatchCompany(ctx context.Context, slug, name string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return i18n.NewError("svc.couldNotSelectTheCompany")
	}
	return s.store.AddWatchedCompany(ctx, slug, name)
}

// UnwatchCompany stops watching an employer.
func (s *SourceService) UnwatchCompany(ctx context.Context, slug string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return i18n.NewError("svc.couldNotSelectTheCompany")
	}
	return s.store.RemoveWatchedCompany(ctx, slug)
}

const maxWatchNotifications = 5

func watchNotifyKey(id int64) string { return fmt.Sprintf("watch:%d", id) }

func watchedJobName(j model.WatchedJob) string {
	if n := strings.TrimSpace(j.WatchedName); n != "" {
		return n
	}
	if n := strings.TrimSpace(j.Company); n != "" {
		return n
	}
	return j.CompanySlug
}

func watchedJobBody(j model.WatchedJob, name string) string {
	if j.Company != "" && !strings.EqualFold(j.Company, name) {
		return j.Title + " · " + j.Company
	}
	return j.Title
}

// notifyWatchedJobs sends at most maxWatchNotifications per-job notifications
// for watched-company jobs first seen since the run start, plus one summary
// for the rest. A watched job is marked notified only after its notification
// succeeded; what could not be sent is retried from the earliest such run
// start (settingWatchSince). With Notify nil nothing is sent or marked.
func (s *SourceService) notifyWatchedJobs(ctx context.Context, since string) {
	if s.Notify == nil {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.sendWatched(ctx, since)
}

// watchRunEnds announces what a run found (see watchRunStarts).
func (s *SourceService) watchRunEnds(ctx context.Context, since string) {
	if s.Notify == nil {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.watchRuns--
	s.sendWatched(ctx, since)
}

func (s *SourceService) sendWatched(ctx context.Context, since string) {
	// Notifications that did not work for months must not announce old postings once they do.
	since = max(s.keepWatchSince(ctx, since), model.FormatTime(model.ParseTime(since).Add(-watchNoticeFor)))
	if s.Quiet != nil && s.Quiet() {
		return
	}
	jobs, err := s.store.NewWatchedJobs(ctx, since)
	if err != nil {
		slog.Error("watchlist scan failed", "err", err)
		return
	}
	pending := make([]model.WatchedJob, 0, len(jobs))
	for _, j := range jobs {
		done, err := s.store.Notified(ctx, watchNotifyKey(j.ID))
		if err != nil {
			slog.Error("watchlist notified check failed", "job", j.ID, "err", err)
			return
		}
		if !done {
			pending = append(pending, j)
		}
	}
	failed := false
	individual := pending
	var rest []model.WatchedJob
	if len(pending) > maxWatchNotifications {
		individual = pending[:maxWatchNotifications]
		rest = pending[maxWatchNotifications:]
	}
	for _, j := range individual {
		name := watchedJobName(j)
		key := watchNotifyKey(j.ID)
		if err := s.Notify(key, i18n.L("svc.watchNewJob", name), watchedJobBody(j, name)); err != nil {
			slog.Warn("watchlist notification failed", "job", j.ID, "err", err)
			failed = true
			continue
		}
		if err := s.store.MarkNotified(ctx, key, time.Now()); err != nil {
			slog.Warn("watchlist notification mark failed", "job", j.ID, "err", err)
		}
	}
	if len(rest) > 0 {
		summaryKey := fmt.Sprintf("watch:summary:%d", rest[0].ID)
		body := i18n.L("svc.watchBody", rest[0].Title, len(rest))
		if err := s.Notify(summaryKey, i18n.L("svc.watchTitle"), body); err != nil {
			slog.Warn("watchlist summary notification failed", "count", len(rest), "err", err)
			failed = true
		} else {
			if err := s.store.MarkNotified(ctx, summaryKey, time.Now()); err != nil {
				slog.Warn("watchlist summary mark failed", "err", err)
			}
			for _, j := range rest {
				if err := s.store.MarkNotified(ctx, watchNotifyKey(j.ID), time.Now()); err != nil {
					slog.Warn("watchlist notification mark failed", "job", j.ID, "err", err)
				}
			}
		}
	}
	if !failed && s.watchRuns == 0 { // another run still needs its start, should the app be closed
		if err := s.store.SetSetting(ctx, settingWatchSince, ""); err != nil {
			slog.Warn("watchlist state", "err", err)
		}
	}
}

// keepWatchSince stores since as the pending run start unless an earlier one is
// stored, and returns the one that counts.
func (s *SourceService) keepWatchSince(ctx context.Context, since string) string {
	if v, err := s.store.GetSetting(ctx, settingWatchSince); err == nil && v != "" && v <= since {
		return v
	}
	if err := s.store.SetSetting(ctx, settingWatchSince, since); err != nil {
		slog.Warn("watchlist state", "err", err)
	}
	return since
}

// watchRunStarts notes a starting fetch run: the app may be closed before it ends.
func (s *SourceService) watchRunStarts(since string) {
	if s.Notify == nil {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.watchRuns++
	s.keepWatchSince(context.Background(), since)
}

// retryWatched sends the watchlist notifications of earlier runs that are late.
func (s *SourceService) retryWatched(ctx context.Context) {
	if s.activeFetch() != nil || s.ytRunning.Load() {
		return // the run sends them when it ends
	}
	if v, err := s.store.GetSetting(ctx, settingWatchSince); err == nil && v != "" {
		s.notifyWatchedJobs(ctx, model.FormatTime(time.Now()))
	}
}

// ErrFetchRunning is returned when a fetch is already in progress.
var ErrFetchRunning = i18n.NewError("svc.aFetchIsAlreadyRunning")

// allFailed reports a run in which no source answered (offline).
func allFailed(p model.FetchProgress) bool { return p.Total > 0 && p.Failed >= p.Total }

// FetchAll starts fetching every company in the background.
func (s *SourceService) FetchAll() error {
	_, err := s.StartFullFetch(context.Background())
	return err
}

// FetchCompany starts fetching one company in the background, or right after the
// run that is active: its list of companies is fixed.
func (s *SourceService) FetchCompany(slug string) error {
	if _, err := s.store.Company(context.Background(), slug); err != nil {
		return err
	}
	_, err := s.start(context.Background(), func(ctx context.Context) error {
		_, err := s.collector.FetchCompanies(ctx, slug)
		return err
	})
	if errors.Is(err, ErrFetchRunning) {
		s.mu.Lock()
		running := s.fetch != nil
		if running && !slices.Contains(s.waiting, slug) {
			s.waiting = append(s.waiting, slug)
		}
		s.mu.Unlock()
		if !running { // it ended just now
			return s.FetchCompany(slug)
		}
		return nil
	}
	return err
}

// endRun marks the active run as ended, or returns the companies that wait for
// it and are fetched first.
func (s *SourceService) endRun(life context.Context) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.waiting
	s.waiting = nil
	if len(next) == 0 || life.Err() != nil {
		s.fetch = nil
		return nil
	}
	return next
}

// start claims the one collector run and executes run in the background. The
// run counts as active from this call on, before the collector itself reports
// progress. It stops with the app or when ctx (the caller's own run) ends;
// done closes when run returns. ErrFetchRunning means another run is active:
// activeFetch says when that one ends.
func (s *SourceService) start(ctx context.Context, run func(context.Context) error) (<-chan struct{}, error) {
	done := make(chan struct{})
	s.mu.Lock()
	if s.fetch != nil {
		s.mu.Unlock()
		return nil, ErrFetchRunning
	}
	s.fetch = done
	life := s.ctx
	s.mu.Unlock()
	s.runTracked(life, func(string) error {
		defer func() {
			for next := s.endRun(life); next != nil; next = s.endRun(life) {
				next = slices.DeleteFunc(next, func(slug string) bool { // removed while it waited
					_, err := s.store.Company(life, slug)
					return err != nil
				})
				if len(next) == 0 {
					continue
				}
				if _, err := s.collector.FetchCompanies(life, next...); err != nil {
					slog.Warn("fetch of an added company", "err", err)
				}
			}
			close(done)
		}()
		rctx, stop := context.WithCancel(life)
		defer stop()
		defer context.AfterFunc(ctx, stop)()
		return run(rctx)
	}, func(err error) {
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("fetch failed", "err", err)
		}
	})
	return done, nil
}

// activeFetch returns a channel that closes when the active collector run
// ends, or nil when none is active.
func (s *SourceService) activeFetch() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetch
}

// runTracked runs run in a background goroutine under the tracking every
// fetch run shares: it stamps since, brackets the run with
// watchRunStarts/watchRunEnds and fires AfterRun at the end, then hands the
// run's error to onEnd (nil skips it). The scan uses a non-cancelled context:
// a failed or cancelled run may still have committed new jobs.
func (s *SourceService) runTracked(ctx context.Context, run func(since string) error, onEnd func(err error)) {
	go func() {
		since := model.FormatTime(time.Now())
		s.watchRunStarts(since)
		err := run(since)
		s.watchRunEnds(context.WithoutCancel(ctx), since)
		if s.AfterRun != nil {
			s.AfterRun(since)
		}
		if onEnd != nil {
			onEnd(err)
		}
	}()
}

// StartFullFetch runs a full fetch in the background: it applies the pack
// defaults first, reports completion on the returned channel and stops when
// ctx ends, so a caller can cancel its own run instead of the service
// lifetime.
func (s *SourceService) StartFullFetch(ctx context.Context) (<-chan struct{}, error) {
	if err := s.ApplyPackDefaults(ctx); err != nil {
		slog.Warn("pack defaults", "err", err)
	}
	return s.start(ctx, func(rctx context.Context) error {
		p, err := s.collector.FetchAll(rctx)
		if err == nil && !allFailed(p) {
			_ = s.store.SetSetting(context.WithoutCancel(rctx), settingLastFullFetch, model.FormatTime(time.Now()))
		}
		return err
	})
}

// enabledSlugs lists the sources a full fetch would include.
func (s *SourceService) enabledSlugs(ctx context.Context) (map[string]bool, error) {
	list, err := s.store.Companies(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, co := range list {
		if !co.Disabled {
			out[co.Slug] = true
		}
	}
	return out, nil
}

// FetchPackDelta fetches, in the background, the sources the pack defaults
// newly switched on for the saved profile, and the job sites that were last
// searched without its roles and cities: it diffs the enabled slugs around
// ApplyPackDefaults and fetches only those. The returned done is nil
// when there is none. The run stops when ctx ends.
func (s *SourceService) FetchPackDelta(ctx context.Context) (<-chan struct{}, error) {
	before, err := s.enabledSlugs(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.ApplyPackDefaults(ctx); err != nil {
		return nil, err
	}
	after, err := s.enabledSlugs(ctx)
	if err != nil {
		return nil, err
	}
	var added []string
	for slug := range after {
		if !before[slug] {
			added = append(added, slug)
		}
	}
	list, err := s.store.Companies(ctx)
	if err != nil {
		return nil, err
	}
	for _, co := range list {
		if before[co.Slug] && s.profileChangedQueries(co) {
			added = append(added, co.Slug)
		}
	}
	if len(added) == 0 {
		return nil, nil
	}
	return s.start(ctx, func(rctx context.Context) error {
		_, err := s.collector.FetchCompanies(rctx, added...)
		return err
	})
}

// YouthallInfo is the status card of the Youthall source.
type YouthallInfo struct {
	Running     bool   `json:"running"`
	LastRunAt   string `json:"lastRunAt"`
	LastError   string `json:"lastError"`
	LastFetched int    `json:"lastFetched"` // pages fetched in the last run
	LastNew     int    `json:"lastNew"`
	Jobs        int    `json:"jobs"`
	Open        int    `json:"open"`
}

// YouthallStatus returns the Youthall run state and job counts.
func (s *SourceService) YouthallStatus(ctx context.Context) (YouthallInfo, error) {
	r, err := s.store.SourceRun(ctx, youthall.Source)
	return YouthallInfo{Running: s.ytRunning.Load(), LastRunAt: r.LastRunAt, LastError: r.LastError,
		LastFetched: r.LastFetched, LastNew: r.LastNew, Jobs: r.Jobs, Open: r.Open}, err
}

// FetchYouthall starts an incremental Youthall run in the background (at
// least 2 s between requests; at most the crawler's per-run page cap).
func (s *SourceService) FetchYouthall() error {
	if !s.ytRunning.CompareAndSwap(false, true) {
		return ErrFetchRunning
	}
	ctx := s.lifetime()
	s.runTracked(ctx, func(since string) error {
		emit := func(p model.FetchProgress) {
			if s.Emit != nil {
				s.Emit(p)
			}
		}
		prog := model.FetchProgress{Running: true, Current: youthall.Source, StartedAt: since}
		emit(prog)
		s.youthall.Progress = func(done, total int) {
			prog.Done, prog.Total = done, total
			emit(prog)
		}
		res, err := s.youthall.Run(ctx)
		prog.Running, prog.FinishedAt = false, model.FormatTime(time.Now())
		prog.NewJobs, prog.JobsSeen, prog.Failed = res.NewJobs, res.Fetched, res.Errors
		if err != nil && !errors.Is(err, context.Canceled) {
			prog.LastError = err.Error()
			slog.Error("youthall run failed", "err", err)
		} else if res.LastError != "" {
			prog.LastError = res.LastError
		}
		emit(prog)
		return err
	}, func(error) { s.ytRunning.Store(false) })
	return nil
}
