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
	// Run performs one full refresh and returns when it is finished. A
	// returned error still counts as an attempt (no hot retry loop).
	Run func(ctx context.Context) error

	last time.Time
}

// NewScheduler starts the activity clock at the persisted last full run, or at
// now (app start) when there is none. After a restart the next run is thus due
// one interval after the previous run, even if the app was closed meanwhile.
func NewScheduler(s Scheduler) *Scheduler {
	s.last = s.Now()
	if at, ok := s.LastRun(context.Background()); ok && at.Before(s.last) {
		s.last = at
	}
	return &s
}

// Step handles one tick and reports whether it started a run.
func (s *Scheduler) Step(ctx context.Context) bool {
	if s.Busy() {
		s.last = s.Now()
		return false
	}
	if at, ok := s.LastRun(ctx); ok && at.After(s.last) {
		s.last = at
	}
	h, err := s.Hours(ctx)
	if err != nil || h <= 0 || s.Now().Sub(s.last) < time.Duration(h)*time.Hour {
		return false
	}
	_ = s.Run(ctx)
	s.last = s.Now()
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
