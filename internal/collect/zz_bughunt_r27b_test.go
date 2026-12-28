package collect

import (
	"context"
	"testing"
	"time"
	"unsafe"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// asleep returns t after the computer slept for d: the wall clock moved on,
// the monotonic clock did not (macOS and Linux stop it during sleep).
func asleep(t time.Time, d time.Duration) time.Time {
	t = t.Add(d)
	(*struct {
		wall uint64
		ext  int64
		loc  *time.Location
	})(unsafe.Pointer(&t)).ext -= int64(d)
	return t
}

func TestBughuntR27BSchedulerCountsSleep(t *testing.T) {
	start := time.Now()
	if got := asleep(start, 8*time.Hour); got.Sub(start) != 0 || got.Round(0).Sub(start.Round(0)) != 8*time.Hour {
		t.Skip("time.Time has another layout in this Go version")
	}
	now, runs := start, 0
	s := NewScheduler(Scheduler{
		Now:     func() time.Time { return now },
		Hours:   func(context.Context) (int, error) { return 6, nil },
		LastRun: func(context.Context) (time.Time, bool) { return time.Time{}, false },
		Busy:    func() bool { return false },
		Run:     func(context.Context) error { runs++; return nil },
	})
	now = asleep(start, 5*time.Hour)
	if s.Step(context.Background()) {
		t.Fatal("ran before the interval")
	}
	now = asleep(start, 8*time.Hour)
	if !s.Step(context.Background()) || runs != 1 {
		t.Fatal("a refresh every 6 hours is not due after 8 hours of sleep")
	}
	now = asleep(start, 15*time.Hour)
	if !s.Step(context.Background()) || runs != 2 {
		t.Fatal("not due again after the second sleep")
	}
}

// The last run was saved while the clock was wrong (a year ahead).
func TestBughuntR27BSchedulerLastRunInFuture(t *testing.T) {
	e := newEnv(2)
	e.last, e.hasLast = e.clock.Now().AddDate(1, 0, 0), true
	s := e.build()
	e.clock.Advance(time.Minute)
	// At once: with a whole interval to wait, an app started every day would
	// never refresh (round 56).
	if !s.Step(context.Background()) {
		t.Fatal("no refresh until the wrong date is reached")
	}
	e.clock.Advance(time.Hour)
	if s.Step(context.Background()) {
		t.Fatal("ran again before the interval")
	}

	// The clock is corrected while the app runs.
	e = newEnv(2)
	s = e.build()
	e.clock.Advance(-365 * 24 * time.Hour)
	s.Step(context.Background())
	e.clock.Advance(2 * time.Hour)
	if !s.Step(context.Background()) {
		t.Fatal("no refresh after the clock was set back")
	}
}

func TestBughuntR27BMinGapLastSuccessInFuture(t *testing.T) {
	ctx := context.Background()
	co := model.Company{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "remotive"}
	c, st := setup(t, &fakeSource{}, []model.Company{co}, nil)
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	for _, tc := range []struct {
		ago  time.Duration
		want int
	}{{time.Hour, 0}, {7 * time.Hour, 1}, {-365 * 24 * time.Hour, 1}} {
		if _, err := st.DB().Exec(`UPDATE companies SET last_success_at = ?`, model.FormatTime(now.Add(-tc.ago))); err != nil {
			t.Fatal(err)
		}
		p, err := c.FetchAll(ctx)
		if err != nil || p.Total != tc.want {
			t.Errorf("last success %v ago: fetched %d sources, want %d (%v)", tc.ago, p.Total, tc.want, err)
		}
	}
}
