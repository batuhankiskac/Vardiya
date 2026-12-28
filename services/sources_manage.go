package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// settingAutoRefreshHours is the settings key of the scheduled refresh
// interval in hours; "" or "0" means off.
const settingAutoRefreshHours = "sources.auto_refresh_hours"

// maxAutoRefreshHours caps the interval so a typo cannot disable refreshing
// for months while the UI still claims it is on.
const maxAutoRefreshHours = 24 * 7

// userATS lists the ATS types a user may add a company for (the adapters that
// need only a board slug).
var userATS = map[model.ATS]bool{
	model.ATSGreenhouse: true, model.ATSLever: true, model.ATSAshby: true,
	model.ATSWorkable: true, model.ATSSmartRecruiters: true, model.ATSRecruitee: true,
}

// SetSourceEnabled switches one source on or off for "fetch all" and
// scheduled runs. A disabled source can still be fetched explicitly.
func (s *SourceService) SetSourceEnabled(ctx context.Context, slug string, enabled bool) error {
	// A hand toggle pins the source against automatic pack defaults.
	_ = s.store.SetSetting(ctx, settingPackManualPrefix+slug, "1")
	return s.store.SetCompanyDisabled(ctx, slug, !enabled)
}

// SetSourceConfig stores the keyword filter and sub-queries of a source. Lines
// are trimmed; empty lines are dropped. Takes effect on the next fetch.
func (s *SourceService) SetSourceConfig(ctx context.Context, slug string, keywords, queries []string) error {
	return s.store.SetCompanyConfig(ctx, slug, cleanLines(keywords), cleanLines(queries))
}

func cleanLines(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, l := range in {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" || seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		out = append(out, l)
	}
	return out
}

var reBoard = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)

// reAshbyBoard: Ashby names a board as its company writes itself, "Flock Safety".
var reAshbyBoard = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(?: [A-Za-z0-9._-]+)*$`)

func userCompany(name string, ats model.ATS, board, region string) (model.Company, error) {
	name, board, region = strings.TrimSpace(name), strings.TrimSpace(board), strings.ToLower(strings.TrimSpace(region))
	if !userATS[ats] {
		return model.Company{}, i18n.NewError("svc.unsupportedATS", ats)
	}
	valid := reBoard.MatchString(board)
	if ats == model.ATSAshby {
		if d, err := url.PathUnescape(board); err == nil {
			board = d // copied from the address: "Flock%20Safety"
		}
		valid = len(board) <= 81 && reAshbyBoard.MatchString(board)
	}
	if !valid {
		return model.Company{}, i18n.NewError("svc.boardNameSlugMayContain")
	}
	if region != "" && region != "eu" {
		return model.Company{}, i18n.NewError("svc.regionMustBeEmptyOr")
	}
	if name == "" {
		name = board
	}
	slug := "u-" + strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(textnorm.Fold(board), "-"), "-")
	return model.Company{Slug: slug, Name: name, ATS: ats, Board: board, Region: region, Countries: []string{},
		Keywords: []string{}, Queries: []string{}, UserAdded: true}, nil
}

// TestCompany fetches a board once (nothing is stored) so the user can check
// an ATS type + slug before adding it.
func (s *SourceService) TestCompany(ctx context.Context, ats model.ATS, board, region string) (collect.ProbeResult, error) {
	co, err := userCompany("", ats, board, region)
	if err != nil {
		return collect.ProbeResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return s.collector.Probe(ctx, co)
}

// AddCompany adds a user company and returns its slug. It does not fetch.
func (s *SourceService) AddCompany(ctx context.Context, name string, ats model.ATS, board, region string) (string, error) {
	co, err := userCompany(name, ats, board, region)
	if err != nil {
		return "", err
	}
	s.addMu.Lock()
	defer s.addMu.Unlock()
	// A listed company would give every job twice; one that is listed for some
	// countries only may be added as a whole.
	if taken, err := s.store.CompanyBoardTaken(ctx, string(co.ATS), co.Board, co.Region); err == nil && taken {
		return "", i18n.NewError("svc.boardExists")
	}
	taken := func() bool { _, err := s.store.Company(ctx, co.Slug); return err == nil }
	if have, err := s.store.Company(ctx, co.Slug); err == nil && have.ATS != co.ATS {
		co.Slug += "-" + string(co.ATS) // the same board name on another platform
	}
	if co.Region != "" && taken() {
		co.Slug += "-" + co.Region
	}
	for base, n := co.Slug, 2; n < 10 && taken(); n++ { // "a.b" and "a-b"
		co.Slug = fmt.Sprintf("%s-%d", base, n)
	}
	was, same := s.store.BoardBefore(ctx, co)
	named := strings.TrimSpace(name) != ""
	if same && !named && was != "" {
		co.Name = was // its jobs and the note on it are under that name
	}
	if err := s.store.AddUserCompany(ctx, co); err != nil {
		if errors.Is(err, store.ErrBadSource) {
			return "", i18n.NewError("svc.boardExists")
		}
		return "", err
	}
	// Removing and adding it again is how a wrong name is put right.
	if !named || !same {
		return co.Slug, nil
	}
	if err := s.store.RenameEmployer(ctx, co.ATS, co.Slug, co.Name); err != nil {
		slog.Warn("employer not renamed", "company", co.Slug, "err", err)
	}
	return co.Slug, nil
}

// RemoveCompany deletes a user-added company (curated ones can only be
// switched off).
func (s *SourceService) RemoveCompany(ctx context.Context, slug string) error {
	return s.store.RemoveUserCompany(ctx, slug)
}

// AutoRefreshHours returns the scheduled refresh interval (0 = off).
func (s *SourceService) AutoRefreshHours(ctx context.Context) (int, error) {
	v, err := s.store.GetSetting(ctx, settingAutoRefreshHours)
	if errors.Is(err, store.ErrNoSetting) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, _ := strconv.Atoi(v)
	return max(0, min(n, maxAutoRefreshHours)), nil
}

// SetAutoRefreshHours sets the scheduled refresh interval in hours while the
// app runs (0 = off).
func (s *SourceService) SetAutoRefreshHours(ctx context.Context, hours int) error {
	if hours < 0 || hours > maxAutoRefreshHours {
		return i18n.NewError("svc.intervalMustBeBetween0", maxAutoRefreshHours)
	}
	return s.store.SetSetting(ctx, settingAutoRefreshHours, strconv.Itoa(hours))
}

// settingLastFullFetch holds the end time (model.TimeFormat) of the last
// "fetch everything" run, manual or scheduled; the scheduler reads it so a
// restart continues the interval instead of restarting it.
const settingLastFullFetch = "sources.last_full_fetch"

// LastFullFetch returns the end time of the last finished full fetch and
// whether it was stored and parseable. It is the single reader of
// settingLastFullFetch, so the parse lives in one place.
func (s *SourceService) LastFullFetch(ctx context.Context) (time.Time, bool) {
	v, err := s.store.GetSetting(ctx, settingLastFullFetch)
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.Parse(model.TimeFormat, v)
	return t, err == nil
}

// refreshHooks are the steps of one scheduled/full refresh pass. They are
// injected so tests can cover ordering and error continuation without sleep
// or network calls.
type refreshHooks struct {
	fetchAll      func(context.Context) (<-chan struct{}, error)
	activeFetch   func() <-chan struct{}
	fetchYouthall func() error
}

// scheduleRefresh runs "fetch all -> wait for its end -> Youthall". Youthall
// is still attempted when the full fetch cannot start or another run is
// active; that run is waited for first so the two never overlap. An
// already-running Youthall is skipped (not an error). Errors are joined and
// returned for logging/tests; collect.Scheduler treats the pass as one
// attempt either way, so a failure cannot cause a hot retry loop.
func scheduleRefresh(ctx context.Context, h refreshHooks) error {
	done, errAll := h.fetchAll(ctx)
	if errors.Is(errAll, ErrFetchRunning) {
		done, errAll = h.activeFetch(), nil
	}
	if err := waitDone(ctx, done); err != nil {
		return errors.Join(errAll, err)
	}
	errYT := h.fetchYouthall()
	if errors.Is(errYT, ErrFetchRunning) {
		errYT = nil
	}
	return errors.Join(errAll, errYT)
}

// newScheduler builds the auto-refresh scheduler over this service's store
// and collectors. The interval is read on every tick so a change in the UI
// applies without a restart; the decision logic lives in collect.Scheduler
// (unit tested with a fake clock).
func (s *SourceService) newScheduler() *collect.Scheduler {
	return collect.NewScheduler(collect.Scheduler{
		Retry:   s.neverRefreshed(context.Background()), // see ServiceStartup
		Now:     time.Now,
		Hours:   s.AutoRefreshHours,
		LastRun: s.LastFullFetch,
		Busy:    func() bool { return s.activeFetch() != nil || s.ytRunning.Load() },
		Run:     s.runScheduledRefresh,
	})
}

// startScheduler runs the auto-refresh loop until ctx ends.
func (s *SourceService) startScheduler(ctx context.Context) {
	sch := s.newScheduler()
	t := time.NewTicker(time.Minute)
	go func() {
		defer t.Stop()
		sch.Loop(ctx, t.C)
	}()
}
