package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// DefaultFirstJobsTopN is how many jobs the onboarding sends to the provider
// for its first ranked list ("İlk ilanların hazırlanıyor").
const DefaultFirstJobsTopN = 10

// firstFetchFresh is how recent a finished full fetch must be for the
// onboarding to skip its own fetch and score straight away. The first-launch
// fetch (SourceService.ServiceStartup) usually finished minutes before.
const firstFetchFresh = 6 * time.Hour

// FirstJobsStatus is the state of the onboarding's "first jobs" run: fetch
// (or wait for the fetch already running), then score the best topN.
// Fetch and scoring details come from the usual collect:progress and
// match:progress events; this only says which phase the run is in.
type FirstJobsStatus struct {
	Active bool `json:"active"`
	// Phase: "" (never started) | fetch | score | done | cancelled | error
	Phase string `json:"phase"`
	// WaitingFetch: the fetch being waited for was started elsewhere (the
	// first-launch fetch or the scheduler), not by this run.
	WaitingFetch bool `json:"waitingFetch"`
	TopN         int  `json:"topN"`    // provider reranks asked for (0 = fetch only)
	Scoring      int  `json:"scoring"` // eligible unscored jobs the scoring run looks at
	// Message is the Turkish one-liner for the end state.
	Message string `json:"message"`
	Error   string `json:"error"`
}

// firstJobsDeps is what the orchestration needs from sources and matching;
// tests replace it with fakes.
type firstJobsDeps struct {
	fetchRunning  func() bool
	lastFullFetch func(ctx context.Context) time.Time
	// startFullFetch starts a full fetch; done closes when it ended.
	startFullFetch func(ctx context.Context) (done <-chan struct{}, err error)
	// fetchNewPackSources applies the pack defaults for the now-saved profile
	// and fetches only the sources that switched on (done is nil when none).
	fetchNewPackSources func(ctx context.Context) (done <-chan struct{}, err error)
	startScoring        func(ctx context.Context, topN int) (int, error)
	scoringActive       func() bool
	cancelScoring       func()
	scoringSummary      func() string
	// fetchError is the error of a last run in which every source failed.
	fetchError func() string
}

// OnboardingService runs the wizard's last step: the user's first ranked
// jobs. It never fights the first-launch fetch: a running fetch is waited
// for, a fresh one is reused, and only otherwise does it fetch itself.
type OnboardingService struct {
	deps firstJobsDeps
	poll time.Duration

	mu     sync.Mutex
	st     FirstJobsStatus
	cancel context.CancelFunc
	scored bool // this run started the current scoring run (Cancel stops it)
}

// NewOnboardingService wires the orchestrator to the real services.
func NewOnboardingService(src *SourceService, m *MatchService) *OnboardingService {
	return &OnboardingService{poll: 500 * time.Millisecond, deps: firstJobsDeps{
		fetchRunning: func() bool { return src.collector.Progress().Running },
		lastFullFetch: func(ctx context.Context) time.Time {
			v, err := src.store.GetSetting(ctx, settingLastFullFetch)
			if err != nil {
				return time.Time{}
			}
			t, _ := time.Parse(model.TimeFormat, v)
			return t
		},
		startFullFetch: func(ctx context.Context) (<-chan struct{}, error) {
			if err := src.ApplyPackDefaults(ctx); err != nil {
				slog.Warn("pack defaults", "err", err)
			}
			return src.startCancellable(ctx, func(rctx context.Context) error {
				p, err := src.collector.FetchAll(rctx)
				if err == nil && !allFailed(p) {
					_ = src.store.SetSetting(context.WithoutCancel(rctx), settingLastFullFetch, model.FormatTime(time.Now()))
				}
				return err
			})
		},
		fetchNewPackSources: func(ctx context.Context) (<-chan struct{}, error) {
			before, err := enabledSlugs(ctx, src)
			if err != nil {
				return nil, err
			}
			if err := src.ApplyPackDefaults(ctx); err != nil {
				return nil, err
			}
			after, err := enabledSlugs(ctx, src)
			if err != nil {
				return nil, err
			}
			var added []string
			for slug := range after {
				if !before[slug] {
					added = append(added, slug)
				}
			}
			if len(added) == 0 {
				return nil, nil
			}
			return src.startCancellable(ctx, func(rctx context.Context) error {
				_, err := src.collector.FetchCompanies(rctx, added...)
				return err
			})
		},
		fetchError: func() string {
			if p := src.collector.Progress(); allFailed(p) {
				return p.LastError
			}
			return ""
		},
		startScoring:   m.StartUnscoredTop,
		scoringActive:  m.engine.Active,
		cancelScoring:  m.engine.Cancel,
		scoringSummary: func() string { return m.engine.Progress().Summary },
	}}
}

// enabledSlugs lists the sources a full fetch would include.
func enabledSlugs(ctx context.Context, src *SourceService) (map[string]bool, error) {
	list, err := src.store.Companies(ctx)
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

// startCancellable is SourceService.start with a done channel and a run that
// also stops when ctx (the onboarding run) is cancelled.
func (s *SourceService) startCancellable(ctx context.Context, run func(context.Context) error) (<-chan struct{}, error) {
	done := make(chan struct{})
	err := s.start(func(life context.Context) error {
		defer close(done)
		rctx, stop := context.WithCancel(life)
		defer stop()
		unhook := context.AfterFunc(ctx, stop)
		defer unhook()
		return run(rctx)
	})
	if err != nil {
		return nil, err
	}
	return done, nil
}

// StartFirstJobs fetches (or waits for / reuses a recent fetch) and then
// scores the best topN eligible unscored jobs. topN <= 0 only fetches (no
// provider configured yet). A run already active is left alone.
func (s *OnboardingService) StartFirstJobs(topN int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Active {
		return nil
	}
	if topN > maxUnscoredTop {
		topN = maxUnscoredTop
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.scored = false
	s.st = FirstJobsStatus{Active: true, Phase: "fetch", TopN: max(topN, 0)}
	go func() {
		defer cancel() // release this run's context only (a later run has its own)
		s.run(ctx, topN)
	}()
	return nil
}

// FirstJobs returns the current state of the run.
func (s *OnboardingService) FirstJobs() FirstJobsStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// CancelFirstJobs stops the run: a fetch this run started and a scoring run
// it started are cancelled; a fetch started elsewhere keeps going (it costs
// no provider quota) but is no longer waited for.
func (s *OnboardingService) CancelFirstJobs() {
	s.mu.Lock()
	c, scored, active := s.cancel, s.scored, s.st.Active
	s.mu.Unlock()
	if !active {
		return
	}
	if c != nil {
		c()
	}
	if scored {
		s.deps.cancelScoring()
	}
}

func (s *OnboardingService) set(f func(st *FirstJobsStatus)) {
	s.mu.Lock()
	f(&s.st)
	s.mu.Unlock()
}

func (s *OnboardingService) finish(phase, msg, errText string) {
	s.set(func(st *FirstJobsStatus) {
		st.Active, st.Phase, st.Message, st.Error = false, phase, msg, errText
	})
}

// wait polls cond until it is false or ctx ends.
func (s *OnboardingService) wait(ctx context.Context, busy func() bool) error {
	for busy() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.poll):
		}
	}
	return ctx.Err()
}

func waitDone(ctx context.Context, done <-chan struct{}) error {
	if done == nil {
		return ctx.Err()
	}
	select {
	case <-done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// finishFetched ends a run without scoring: with msg, or with the error when
// no source could be reached.
func (s *OnboardingService) finishFetched(msg string) {
	if s.deps.fetchError != nil {
		if e := s.deps.fetchError(); e != "" {
			s.finish("error", "", e)
			return
		}
	}
	s.finish("done", msg, "")
}

func (s *OnboardingService) run(ctx context.Context, topN int) {
	if err := s.fetchPhase(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			s.finish("cancelled", i18n.L("svc.stopped"), "")
			return
		}
		// A failed fetch still leaves whatever was fetched before: go on.
		slog.Warn("onboarding fetch", "err", err)
	}
	if topN <= 0 {
		s.finishFetched(i18n.L("svc.jobsFetched"))
		return
	}
	s.set(func(st *FirstJobsStatus) { st.Phase, st.WaitingFetch = "score", false })
	n, err := s.startScoring(ctx, topN)
	switch {
	case errors.Is(err, context.Canceled):
		s.finish("cancelled", i18n.L("svc.stopped"), "")
		return
	case errors.Is(err, ErrNoUnscored):
		s.finishFetched(i18n.L("svc.noUnscoredFound"))
		return
	case err != nil:
		s.finish("error", "", err.Error())
		return
	}
	s.set(func(st *FirstJobsStatus) { st.Scoring = n })
	if err := s.wait(ctx, s.deps.scoringActive); err != nil {
		s.finish("cancelled", i18n.L("svc.stopped"), "")
		return
	}
	s.finish("done", s.deps.scoringSummary(), "")
}

// fetchPhase makes sure a fetch has run for the saved profile, without ever
// starting a second fetch next to a running one.
func (s *OnboardingService) fetchPhase(ctx context.Context) error {
	if s.deps.fetchRunning() {
		s.set(func(st *FirstJobsStatus) { st.WaitingFetch = true })
		if err := s.wait(ctx, s.deps.fetchRunning); err != nil {
			return err
		}
		return s.fetchPackDelta(ctx)
	}
	if last := s.deps.lastFullFetch(ctx); !last.IsZero() && time.Since(last).Abs() < firstFetchFresh {
		return s.fetchPackDelta(ctx)
	}
	done, err := s.deps.startFullFetch(ctx)
	if errors.Is(err, ErrFetchRunning) {
		// Lost a race with the scheduler: wait for its run instead.
		s.set(func(st *FirstJobsStatus) { st.WaitingFetch = true })
		if err := s.wait(ctx, s.deps.fetchRunning); err != nil {
			return err
		}
		return s.fetchPackDelta(ctx)
	}
	if err != nil {
		return err
	}
	return waitDone(ctx, done)
}

// fetchPackDelta fetches the sources the saved profile switched on (e.g. the
// Teknoloji pack) that the earlier fetch, run before the profile existed,
// did not include.
func (s *OnboardingService) fetchPackDelta(ctx context.Context) error {
	done, err := s.deps.fetchNewPackSources(ctx)
	if errors.Is(err, ErrFetchRunning) {
		return nil // someone else is fetching; their run covers it soon enough
	}
	if err != nil {
		return err
	}
	s.set(func(st *FirstJobsStatus) { st.WaitingFetch = false })
	return waitDone(ctx, done)
}

// startScoring retries while another matching run (autopilot, a click on
// "Eşleştir") holds the engine, so the onboarding queues behind it.
func (s *OnboardingService) startScoring(ctx context.Context, topN int) (int, error) {
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		s.mu.Lock()
		n, err := s.deps.startScoring(ctx, topN)
		if err == nil {
			s.scored = true
		}
		s.mu.Unlock()
		if !errors.Is(err, match.ErrBusy) {
			return n, err
		}
		if err := s.wait(ctx, s.deps.scoringActive); err != nil {
			return 0, err
		}
	}
}
