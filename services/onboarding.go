package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/profile"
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
	// activeFetch closes when the fetch running now ends (nil = none).
	activeFetch   func() <-chan struct{}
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
	// scoringError is why jobs of the last scoring run failed ("" when none did), and
	// whether every one of them failed.
	scoringError func() (reason string, all bool)
	// profileVersion changes with everything the user saves that decides about jobs.
	profileVersion func() string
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
	// version is the profile this run works with; again: another one was saved while it
	// scored, so it starts over.
	version string
	again   bool
	// askedAgain: the step was entered again while the run collected ("Back", another role).
	askedAgain bool
}

// NewOnboardingService wires the orchestrator to the real services, through
// their public methods only.
func NewOnboardingService(src *SourceService, m *MatchService) *OnboardingService {
	return &OnboardingService{poll: 500 * time.Millisecond, deps: firstJobsDeps{
		activeFetch: src.activeFetch,
		lastFullFetch: func(ctx context.Context) time.Time {
			t, _ := src.LastFullFetch(ctx)
			return t
		},
		startFullFetch:      src.StartFullFetch,
		fetchNewPackSources: src.FetchPackDelta,
		fetchError: func() string {
			if p := src.Progress(); allFailed(p) {
				return p.LastError
			}
			return ""
		},
		startScoring:   m.StartUnscoredTop,
		scoringActive:  func() bool { return m.Progress().Active },
		cancelScoring:  m.Cancel,
		scoringSummary: func() string { return m.Progress().Summary },
		scoringError: func() (string, bool) {
			p := m.Progress()
			if p.Failed == 0 {
				return "", false // LastError may be a note only, e.g. a run without embeddings
			}
			return p.LastError, p.Failed >= p.Reranked
		},
		profileVersion: func() string {
			p, err := m.file.Load()
			if err != nil {
				return ""
			}
			return profile.MatchVersion(p)
		},
	}}
}

// StartFirstJobs fetches (or waits for / reuses a recent fetch) and then
// scores the best topN eligible unscored jobs. topN <= 0 only fetches (no
// provider configured yet). A run that still collects takes over a higher topN; one that
// scores for a profile saved anew since then starts over.
func (s *OnboardingService) StartFirstJobs(topN int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	topN = min(topN, maxUnscoredTop)
	if s.st.Active {
		if s.st.Phase == "fetch" { // the provider was connected while it collects
			s.st.TopN = max(s.st.TopN, topN)
			s.askedAgain = true
		} else if topN > 0 && s.version != s.profileVersion() {
			s.again = true
			if s.scored { // the rest would be paid for and judged by the old wishes
				s.deps.cancelScoring()
			}
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.scored, s.again, s.askedAgain = false, false, false
	s.st = FirstJobsStatus{Active: true, Phase: "fetch", TopN: max(topN, 0)}
	go func() {
		defer cancel() // release this run's context only (a later run has its own)
		s.run(ctx)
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

// waitDone waits until done closes (nil = nothing to wait for) or ctx ends.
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

func (s *OnboardingService) profileVersion() string {
	if s.deps.profileVersion == nil {
		return ""
	}
	return s.deps.profileVersion()
}

func (s *OnboardingService) run(ctx context.Context) {
	for s.runOnce(ctx) {
		s.set(func(st *FirstJobsStatus) { st.Phase, st.Scoring = "fetch", 0 })
	}
}

// startOver reports, once, that the profile was changed while the run scored.
func (s *OnboardingService) startOver() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	again := s.again
	s.again, s.scored = false, s.scored && !again
	return again
}

// runOnce collects and scores; true asks for another round.
func (s *OnboardingService) runOnce(ctx context.Context) bool {
	if err := s.fetchPhase(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			s.finish("cancelled", i18n.L("svc.stopped"), "")
			return false
		}
		// A failed fetch still leaves whatever was fetched before: go on.
		slog.Warn("onboarding fetch", "err", err)
	}
	topN := s.FirstJobs().TopN
	if topN <= 0 {
		s.finishFetched(i18n.L("svc.jobsFetched"))
		return false
	}
	s.mu.Lock()
	if s.askedAgain { // since the last fetch looked
		s.askedAgain = false
		s.mu.Unlock()
		return true
	}
	s.st.Phase, s.st.WaitingFetch = "score", false
	s.version = s.profileVersion()
	s.mu.Unlock()
	n, err := s.startScoring(ctx, topN)
	switch {
	case ctx.Err() == nil && s.startOver():
		if err == nil { // begun a moment ago, for the old wishes
			s.deps.cancelScoring()
			_ = s.wait(ctx, s.deps.scoringActive)
		}
		return true
	case errors.Is(err, context.Canceled):
		s.finish("cancelled", i18n.L("svc.stopped"), "")
		return false
	case errors.Is(err, ErrNoUnscored):
		s.finishFetched(i18n.L("svc.noUnscoredFound"))
		return false
	case err != nil:
		s.finish("error", "", err.Error())
		return false
	}
	s.set(func(st *FirstJobsStatus) { st.Scoring = n })
	if err := s.wait(ctx, s.deps.scoringActive); err != nil {
		s.finish("cancelled", i18n.L("svc.stopped"), "")
		return false
	}
	// In one step with the end of the run: a call after it starts a new one.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.again {
		s.again, s.scored = false, false
		return true
	}
	phase, reason := "done", ""
	if s.deps.scoringError != nil {
		var all bool
		if reason, all = s.deps.scoringError(); reason != "" && all {
			phase = "error"
		}
	}
	s.st.Active, s.st.Phase, s.st.Message, s.st.Error = false, phase, s.deps.scoringSummary(), reason
	return false
}

// fetchPhase makes sure a fetch has run for the saved profile, without ever
// starting a second fetch next to a running one.
func (s *OnboardingService) fetchPhase(ctx context.Context) error {
	active := s.deps.activeFetch()
	if active == nil {
		if last := s.deps.lastFullFetch(ctx); !last.IsZero() && time.Since(last).Abs() < firstFetchFresh {
			return s.fetchPackDelta(ctx)
		}
		done, err := s.deps.startFullFetch(ctx)
		if !errors.Is(err, ErrFetchRunning) {
			if err != nil {
				return err
			}
			if err := waitDone(ctx, done); err != nil {
				return err
			}
			s.mu.Lock()
			again := s.askedAgain
			s.mu.Unlock()
			if again {
				return s.fetchPackDelta(ctx) // search for roles added meanwhile too
			}
			return nil
		}
		active = s.deps.activeFetch() // lost a race with the scheduler: wait for its run instead
	}
	s.set(func(st *FirstJobsStatus) { st.WaitingFetch = true })
	if err := waitDone(ctx, active); err != nil {
		return err
	}
	return s.fetchPackDelta(ctx)
}

// fetchPackDelta fetches the sources the saved profile switched on (e.g. the
// Teknoloji pack) that the earlier fetch, run before the profile existed,
// did not include. A role added while it fetches is searched for in another round.
func (s *OnboardingService) fetchPackDelta(ctx context.Context) error {
	for {
		s.mu.Lock()
		s.askedAgain = false
		s.mu.Unlock()
		if err := s.fetchDeltaOnce(ctx); err != nil {
			return err
		}
		s.mu.Lock()
		again := s.askedAgain
		s.mu.Unlock()
		if !again {
			return nil
		}
	}
}

func (s *OnboardingService) fetchDeltaOnce(ctx context.Context) error {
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

var errStartOver = errors.New("the profile changed")

// startScoring retries while another matching run (autopilot, a click on
// "Eşleştir") holds the engine, so the onboarding queues behind it.
func (s *OnboardingService) startScoring(ctx context.Context, topN int) (int, error) {
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		s.mu.Lock()
		if s.again { // changed while it queued: look for the new roles first
			s.mu.Unlock()
			return 0, errStartOver
		}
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
