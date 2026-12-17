package collect

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

type schedEnv struct {
	clock   *fakeClock
	hours   int
	last    time.Time
	hasLast bool
	busy    bool
	runs    int
	run     func()
}

func (e *schedEnv) build() *Scheduler {
	return NewScheduler(Scheduler{
		Now:     e.clock.Now,
		Hours:   func(context.Context) (int, error) { return e.hours, nil },
		LastRun: func(context.Context) (time.Time, bool) { return e.last, e.hasLast },
		Busy:    func() bool { return e.busy },
		Run: func(context.Context) error {
			e.runs++
			if e.run != nil {
				e.run()
			}
			e.last, e.hasLast = e.clock.Now(), true
			return nil
		},
	})
}

func newEnv(hours int) *schedEnv {
	return &schedEnv{clock: &fakeClock{t: time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)}, hours: hours}
}

func TestSchedulerFiresAtInterval(t *testing.T) {
	e := newEnv(2)
	s := e.build()
	ctx := context.Background()
	e.clock.Advance(119 * time.Minute)
	if s.Step(ctx) {
		t.Fatal("fired before the interval")
	}
	e.clock.Advance(time.Minute)
	if !s.Step(ctx) || e.runs != 1 {
		t.Fatalf("did not fire at the interval (runs=%d)", e.runs)
	}
	// The clock restarts after a run.
	e.clock.Advance(time.Hour)
	if s.Step(ctx) {
		t.Fatal("fired again too early")
	}
	e.clock.Advance(time.Hour)
	if !s.Step(ctx) || e.runs != 2 {
		t.Fatalf("second run missing (runs=%d)", e.runs)
	}
}

func TestSchedulerOffNeverRuns(t *testing.T) {
	e := newEnv(0)
	s := e.build()
	for range 5 {
		e.clock.Advance(48 * time.Hour)
		if s.Step(context.Background()) {
			t.Fatal("ran while off")
		}
	}
	// Switching on takes effect without a restart, counted from the last activity.
	e.hours = 1
	if !s.Step(context.Background()) {
		t.Fatal("did not run after being switched on")
	}
}

func TestSchedulerSkipsWhileBusyAndRestartsClock(t *testing.T) {
	e := newEnv(1)
	s := e.build()
	ctx := context.Background()
	e.clock.Advance(90 * time.Minute)
	e.busy = true
	if s.Step(ctx) {
		t.Fatal("ran while another fetch was active")
	}
	e.busy = false
	e.clock.Advance(30 * time.Minute)
	if s.Step(ctx) {
		t.Fatal("interval must restart after the other fetch")
	}
	e.clock.Advance(30 * time.Minute)
	if !s.Step(ctx) {
		t.Fatal("did not run one interval after the busy period")
	}
}

func TestSchedulerNeverOverlapsItself(t *testing.T) {
	e := newEnv(1)
	var inFlight, maxInFlight atomic.Int32
	e.run = func() {
		n := inFlight.Add(1)
		if n > maxInFlight.Load() {
			maxInFlight.Store(n)
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
	}
	s := e.build()
	tick := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); s.Loop(ctx, tick) }()
	e.clock.Advance(2 * time.Hour)
	// Unbuffered channel: the second send only succeeds once the first
	// (blocking) Step returned, so ticks queue instead of running in parallel.
	tick <- time.Time{}
	tick <- time.Time{}
	tick <- time.Time{}
	cancel()
	wg.Wait()
	if maxInFlight.Load() != 1 {
		t.Fatalf("overlapping runs: %d", maxInFlight.Load())
	}
	if e.runs != 1 {
		t.Fatalf("runs = %d, want 1 (later ticks are inside the new interval)", e.runs)
	}
}

func TestSchedulerRestartContinuesFromLastRun(t *testing.T) {
	// Last full run was 50 minutes before the app (re)started; interval 1 h.
	e := newEnv(1)
	e.last, e.hasLast = e.clock.Now().Add(-50*time.Minute), true
	s := e.build()
	ctx := context.Background()
	e.clock.Advance(9 * time.Minute)
	if s.Step(ctx) {
		t.Fatal("ran before the interval since the last run")
	}
	e.clock.Advance(time.Minute)
	if !s.Step(ctx) {
		t.Fatal("restart restarted the interval instead of continuing it")
	}
}

func TestSchedulerPersistedRunNewerThanMemoryWins(t *testing.T) {
	// A manual full fetch (persisted) during the session defers the next run.
	e := newEnv(1)
	s := e.build()
	ctx := context.Background()
	e.clock.Advance(40 * time.Minute)
	e.last, e.hasLast = e.clock.Now(), true
	e.clock.Advance(30 * time.Minute)
	if s.Step(ctx) {
		t.Fatal("ignored the persisted last run")
	}
	e.clock.Advance(30 * time.Minute)
	if !s.Step(ctx) {
		t.Fatal("did not run one interval after the persisted last run")
	}
}
