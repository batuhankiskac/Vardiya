package collect

import (
	"context"
	"math/rand"
	"testing"
	"time"
)

// Weeks of a laptop: asleep, without a network in the morning, the app started
// again, the clock wrong for a while, the user fetching by hand. When it has
// been awake and online for a good hour, the pool is not older than the
// interval; a refresh is never done twice within it, and never while it is off.
func TestBughuntR39CSchedulerWeeks(t *testing.T) {
	for seed := int64(1); seed <= 100 && !t.Failed(); seed++ {
		r := rand.New(rand.NewSource(seed))
		now := time.Date(2026, 11, 2, 7, 0, 0, 0, time.UTC)
		hours := []int{1, 6, 12, 24, 168}[r.Intn(5)]
		on := hours
		var saved, good, hand time.Time // the stored and the true end of the last full run, the last one by hand
		saved, good = now, now          // a first start without one refreshes by itself (services)
		online, busy := true, false
		tries := 0
		build := func() *Scheduler {
			return NewScheduler(Scheduler{
				Now:     func() time.Time { return now },
				Hours:   func(context.Context) (int, error) { return on, nil },
				LastRun: func(context.Context) (time.Time, bool) { return saved, !saved.IsZero() },
				Busy:    func() bool { return busy },
				Run: func(context.Context) error {
					tries++
					if on == 0 {
						t.Errorf("seed %d: ran while off", seed)
					}
					now = now.Add(time.Duration(1+r.Intn(5)) * time.Minute)
					if online {
						if !good.IsZero() && now.Sub(good) < time.Duration(hours)*time.Hour {
							t.Errorf("seed %d %s: refreshed %s after the last time, every %d h is set", seed, now, now.Sub(good), hours)
						}
						good = now
						saved = now.Truncate(time.Second)
					}
					return nil
				},
			})
		}
		s := build()
		up := now // awake, online, idle and on since
		for day := 0; day < 21; day++ {
			morning := time.Date(2026, 11, 2+day, 7, r.Intn(60), 0, 0, time.UTC)
			if now.Before(morning) {
				now = morning // asleep or switched off until then
			}
			if r.Intn(3) == 0 {
				s = build()
			}
			online, up = r.Intn(2) == 0, now
			netAt := now.Add(time.Duration(r.Intn(180)) * time.Minute)
			off := on
			if r.Intn(8) == 0 {
				on = 0
			}
			tried := tries
			for now.Before(morning.Add(12 * time.Hour)) {
				if !online && now.After(netAt) {
					online, up = true, now
				}
				if r.Intn(400) == 0 { // the user fetches everything
					busy = true
					s.Step(context.Background())
					now = now.Add(3 * time.Minute)
					s.Step(context.Background())
					busy = false
					hand = now // starts the interval again, whatever it brought
					if online {
						good, saved = now, now.Truncate(time.Second)
					}
				}
				s.Step(context.Background())
				since := good
				if hand.After(since) {
					since = hand
				}
				if on > 0 && online && now.Sub(up) > 70*time.Minute {
					if d := time.Duration(hours)*time.Hour + 70*time.Minute; now.Sub(since) > d {
						t.Errorf("seed %d %s: online since %s, last refresh %s, every %d h is set", seed, now.Format("01-02 15:04"), up.Format("15:04"), since.Format("01-02 15:04"), hours)
						break
					}
				}
				now = now.Add(time.Minute)
			}
			if tries-tried > 13 {
				t.Errorf("seed %d: %d runs on one day", seed, tries-tried)
			}
			if on == 0 {
				on = off
				if on == 0 {
					on = hours
				}
			}
		}
	}
}
