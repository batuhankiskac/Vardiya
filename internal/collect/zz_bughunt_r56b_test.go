package collect

import (
	"context"
	"testing"
	"time"
)

// A scheduled refresh without a network is tried again after an hour. The
// Youthall pass, which starts when the refresh returns, is "busy" for a while:
// that must not turn the hour into a whole interval.
func TestR56BRetryAfterOfflineSurvivesYouthall(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offline bool
		busyFor int // minutes Youthall runs after the refresh
		want    time.Duration
	}{
		{"control: offline, Youthall ends at once", true, 0, time.Hour},
		{"control: online, Youthall runs 3 min", false, 3, 24 * time.Hour},
		{"offline, Youthall runs 3 min", true, 3, time.Hour},
	} {
		now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
		last := now.Add(-25 * time.Hour)
		var busyUntil, first, second time.Time
		s := NewScheduler(Scheduler{
			Now:     func() time.Time { return now },
			Hours:   func(context.Context) (int, error) { return 24, nil },
			LastRun: func(context.Context) (time.Time, bool) { return last, true },
			Busy:    func() bool { return now.Before(busyUntil) },
			Run: func(context.Context) error {
				if first.IsZero() {
					first = now
					busyUntil = now.Add(time.Duration(tc.busyFor)*time.Minute + time.Second)
				} else if second.IsZero() {
					second = now
				}
				if !tc.offline {
					last = now
				}
				return nil
			},
		})
		for i := 0; i < 30*60 && second.IsZero(); i++ {
			s.Step(context.Background())
			now = now.Add(time.Minute)
		}
		if got := second.Sub(first); got < tc.want-time.Minute || got > tc.want+10*time.Minute {
			t.Errorf("%s: next refresh after %s, want about %s", tc.name, got, tc.want)
		}
	}
}

// The end of the last full run was saved while the clock was some days ahead.
// The app is opened each morning and closed each evening.
func TestR56BFutureLastRunWithDailyRestarts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved time.Duration // of the stored last run, from now
	}{
		{"control: yesterday", -24 * time.Hour},
		{"saved 20 days ahead", 20 * 24 * time.Hour},
	} {
		day0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
		last, runs := day0.Add(tc.saved), 0
		for d := range 14 {
			now := day0.AddDate(0, 0, d)
			s := NewScheduler(Scheduler{
				Now:     func() time.Time { return now },
				Hours:   func(context.Context) (int, error) { return 24, nil },
				LastRun: func(context.Context) (time.Time, bool) { return last, true },
				Busy:    func() bool { return false },
				Run:     func(context.Context) error { runs++; last = now; return nil },
			})
			for range 10 * 60 {
				now = now.Add(time.Minute)
				s.Step(context.Background())
			}
		}
		if runs < 12 {
			t.Errorf("%s: %d refreshes in 14 days with \"every 24 hours\"", tc.name, runs)
		}
	}
}
