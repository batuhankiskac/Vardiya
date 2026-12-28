package collect

import (
	"context"
	"time"
)

// Scheduler decides, on every tick, whether the periodic "fetch everything"
// run is due. All time and state access is injected so tests can drive it with
// a fake clock and a manual tick channel.
//
// Rules (see Step): interval 0 = never; never start while something else is
// fetching (and count that as activity, so the interval restarts when it
// ends); due time = max(in-memory last activity, persisted last full run)
// + interval, where the in-memory clock starts at the persisted last run, so a
// restart neither delays the next run by a whole interval nor forgets it; Run blocks, so the scheduler itself
// can never overlap two runs.
type Scheduler struct {
	// Now returns the current time.
	Now func() time.Time
	// Hours returns the configured interval in hours (<= 0 means off).
	Hours func(ctx context.Context) (int, error)
	// LastRun returns the persisted end time of the last full run.
	LastRun func(ctx context.Context) (time.Time, bool)
	// Busy reports a fetch started elsewhere (manual run, Youthall crawl).
	Busy func() bool
	// Run performs one full refresh and returns when it is finished. When it
	// did not move LastRun it is tried again after retryAfter.
	Run func(ctx context.Context) error

	// Retry: the last refresh reached no source, so the next one is due after
	// retryAfter. Set at the start when the app makes a first refresh by itself.
	Retry bool

	last time.Time
}

// retryAfter is the pause after a refresh that reached no source.
const retryAfter = time.Hour

// NewScheduler starts the activity clock at the persisted last full run, or at
// now (app start) when there is none. After a restart the next run is thus due
// one interval after the previous run, even if the app was closed meanwhile.
func NewScheduler(s Scheduler) *Scheduler {
	s.last = s.now()
	if at, ok := s.LastRun(context.Background()); ok {
		s.last = at
		if at.After(s.now()) {
			s.last = time.Time{} // saved while the clock was wrong: due now
		}
	}
	return &s
}

// now is the wall clock: the monotonic one, which Sub prefers, stops while the
// computer sleeps, so a laptop closed overnight would miss its refresh.
func (s *Scheduler) now() time.Time { return s.Now().Round(0) }

// Step handles one tick and reports whether it started a run.
func (s *Scheduler) Step(ctx context.Context) bool {
	now := s.now()
	if s.Busy() {
		if !s.Retry { // the Youthall pass follows a refresh that failed, too
			s.last = now
		}
		return false
	}
	if s.last.After(now) { // the clock was set back
		s.last = now
		return false
	}
	// A time in the future was saved while the clock was wrong.
	if at, ok := s.LastRun(ctx); ok && at.After(s.last) && !at.After(now) {
		s.last, s.Retry = at, false
	}
	h, err := s.Hours(ctx)
	if err != nil || h <= 0 {
		return false
	}
	wait := time.Duration(h) * time.Hour
	if s.Retry {
		wait = min(wait, retryAfter)
	}
	if now.Sub(s.last) < wait {
		return false
	}
	_ = s.Run(ctx)
	s.last = s.now()
	// Not a full run: no source could be reached. A laptop that is offline every
	// morning would otherwise never refresh.
	at, ok := s.LastRun(ctx)
	s.Retry = !ok || at.Before(now.Truncate(time.Second)) || at.After(s.last)
	return true
}

// Loop calls Step on every tick until ctx ends.
func (s *Scheduler) Loop(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			s.Step(ctx)
		}
	}
}
