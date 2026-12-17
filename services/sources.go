package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/youthall"
)

// EventCollectProgress carries model.FetchProgress while a fetch runs.
const EventCollectProgress = "collect:progress"

// SourceService serves the Sources screen and starts fetches. Fetches run in
// the background on the service's lifetime context (cancelled at shutdown);
// the UI follows them through EventCollectProgress.
type SourceService struct {
	store     *store.Store
	collector *collect.Collector
	youthall  *youthall.Crawler
	// Emit publishes progress snapshots (set by main; nil in tests).
	Emit func(model.FetchProgress)
	// AfterRun is called after every fetch run with the time it started, so
	// the pipeline can auto-extract new jobs.
	AfterRun func(since string)

	ytRunning atomic.Bool

	mu  sync.Mutex
	ctx context.Context
}

// NewSourceService binds the service to a store and collector.
func NewSourceService(st *store.Store, c *collect.Collector, yt *youthall.Crawler) *SourceService {
	return &SourceService{store: st, collector: c, youthall: yt, ctx: context.Background()}
}

// ServiceStartup keeps the app lifetime context and, on a fresh database,
// starts a first fetch so the inbox is not empty on first launch.
func (s *SourceService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	s.startScheduler(ctx)
	if st, err := s.store.Stats(ctx); err == nil && st.Jobs == 0 {
		_ = s.FetchAll()
	}
	return nil
}

func (s *SourceService) lifetime() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// ListSources returns every curated company with job counts and fetch health.
func (s *SourceService) ListSources(ctx context.Context) ([]model.SourceStatus, error) {
	return s.store.SourceStatuses(ctx)
}

// Progress returns the state of the current or last fetch run.
func (s *SourceService) Progress() model.FetchProgress {
	return s.collector.Progress()
}

// ErrFetchRunning is returned when a fetch is already in progress.
var ErrFetchRunning = errors.New("bir çekme işlemi zaten sürüyor")

// FetchAll starts fetching every company in the background.
func (s *SourceService) FetchAll() error {
	return s.start(func(ctx context.Context) error {
		_, err := s.collector.FetchAll(ctx)
		if err == nil {
			_ = s.store.SetSetting(context.Background(), settingLastFullFetch, model.FormatTime(time.Now()))
		}
		return err
	})
}

// FetchCompany starts fetching one company in the background.
func (s *SourceService) FetchCompany(slug string) error {
	if _, err := s.store.Company(context.Background(), slug); err != nil {
		return err
	}
	return s.start(func(ctx context.Context) error {
		_, err := s.collector.FetchCompanies(ctx, slug)
		return err
	})
}

func (s *SourceService) start(run func(context.Context) error) error {
	if s.collector.Progress().Running {
		return ErrFetchRunning
	}
	ctx := s.lifetime()
	go func() {
		since := model.FormatTime(time.Now())
		defer func() {
			if s.AfterRun != nil {
				s.AfterRun(since)
			}
		}()
		if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			if errors.Is(err, collect.ErrBusy) {
				return
			}
			slog.Error("fetch failed", "err", err)
		}
	}()
	return nil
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
	go func() {
		defer s.ytRunning.Store(false)
		since := model.FormatTime(time.Now())
		defer func() {
			if s.AfterRun != nil {
				s.AfterRun(since)
			}
		}()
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
	}()
	return nil
}
