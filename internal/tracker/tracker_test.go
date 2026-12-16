package tracker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

var istanbul = time.FixedZone("TRT", 3*3600)

// Wednesday 16 Dec 2026, 10:00 local.
var now = time.Date(2026, 12, 16, 10, 0, 0, 0, istanbul)

func at(d time.Time) string { return model.FormatTime(d) }

func TestGroup(t *testing.T) {
	mk := func(id int64, d time.Time) model.DeadlineItem { return model.DeadlineItem{JobID: id, At: at(d)} }
	items := []model.DeadlineItem{
		mk(1, now.Add(-26*time.Hour)),                         // yesterday 08:00
		mk(2, now.Add(-2*time.Hour)),                          // today 08:00, already passed: still today
		mk(3, time.Date(2026, 12, 16, 23, 0, 0, 0, istanbul)), // later today
		mk(4, time.Date(2026, 12, 17, 0, 30, 0, 0, istanbul)), // tomorrow 00:30 local (21:30 UTC on the 16th)
		mk(5, time.Date(2026, 12, 23, 9, 0, 0, 0, istanbul)),  // exactly 7 days ahead
		mk(6, time.Date(2026, 12, 24, 9, 0, 0, 0, istanbul)),  // 8 days
	}
	g := Group(items, now)
	ids := func(b []model.DeadlineItem) []int64 {
		var o []int64
		for _, i := range b {
			o = append(o, i.JobID)
		}
		return o
	}
	check := func(name string, got []model.DeadlineItem, want ...int64) {
		t.Helper()
		g := ids(got)
		if len(g) != len(want) {
			t.Fatalf("%s = %v, want %v", name, g, want)
		}
		for i := range g {
			if g[i] != want[i] {
				t.Fatalf("%s = %v, want %v", name, g, want)
			}
		}
	}
	check("overdue", g.Overdue, 1)
	check("today", g.Today, 2, 3)
	check("week", g.Week, 4, 5)
	check("later", g.Later, 6)
}

func TestWeekStart(t *testing.T) {
	if got := WeekStart(now); !got.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, istanbul)) {
		t.Fatalf("wednesday -> %v", got)
	}
	sun := time.Date(2026, 12, 20, 15, 0, 0, 0, istanbul)
	if got := WeekStart(sun); !got.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, istanbul)) {
		t.Fatalf("sunday -> %v", got)
	}
}

func TestItemsAndDue(t *testing.T) {
	jobs := []model.TrackedJob{
		{ID: 1, State: model.StateSaved, Deadline: at(now.Add(30 * time.Hour))},                                // notify
		{ID: 2, State: model.StateSaved, Deadline: at(now.Add(72 * time.Hour))},                                // too far
		{ID: 3, State: model.StateSaved, Deadline: at(now.Add(-time.Hour))},                                    // passed: no notice
		{ID: 4, State: model.StateApplied, Deadline: at(now.Add(time.Hour))},                                   // applied: deadline irrelevant
		{ID: 5, State: model.StateInterview, NextAction: "Mülakat", NextActionAt: at(now.Add(4 * time.Hour))},  // today
		{ID: 6, State: model.StateInterview, NextAction: "Mülakat", NextActionAt: at(now.Add(30 * time.Hour))}, // tomorrow
		{ID: 7, State: model.StateRejected, NextActionAt: at(now.Add(time.Hour))},                              // rejected: ignored
		{ID: 8, State: model.StateSaved, Closed: true, Deadline: at(now.Add(time.Hour))},                       // closed posting
	}
	items := Items(jobs)
	due := Due(items, now)
	keys := map[string]bool{}
	for _, n := range due {
		keys[n.Key] = true
	}
	if !keys["deadline:1:"+jobs[0].Deadline] || !keys["action:5:"+jobs[4].NextActionAt] || len(due) != 2 {
		t.Fatalf("due keys = %v", keys)
	}
}

type fakeStore struct {
	jobs []model.TrackedJob
	seen map[string]bool
}

func (f *fakeStore) ListTracked(context.Context) ([]model.TrackedJob, error) { return f.jobs, nil }
func (f *fakeStore) Notified(_ context.Context, k string) (bool, error)      { return f.seen[k], nil }
func (f *fakeStore) MarkNotified(_ context.Context, k string, _ time.Time) error {
	f.seen[k] = true
	return nil
}

func TestCheckerDedup(t *testing.T) {
	st := &fakeStore{seen: map[string]bool{}, jobs: []model.TrackedJob{
		{ID: 1, State: model.StateSaved, Deadline: at(now.Add(10 * time.Hour))},
	}}
	var sent []Notice
	c := &Checker{Store: st, Now: func() time.Time { return now }, Send: func(n Notice) error { sent = append(sent, n); return nil }}
	for i := 0; i < 3; i++ { // hourly checks must not repeat
		if _, err := c.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 1 {
		t.Fatalf("sent %d times", len(sent))
	}
	// Moving the deadline is a new key: notifies again.
	st.jobs[0].Deadline = at(now.Add(20 * time.Hour))
	if n, _ := c.Run(context.Background()); n != 1 || len(sent) != 2 {
		t.Fatalf("rescheduled: n=%d sent=%d", n, len(sent))
	}
	// A failed send is retried, not marked.
	st.jobs[0].Deadline = at(now.Add(22 * time.Hour))
	fail := true
	c.Send = func(n Notice) error {
		if fail {
			return errors.New("denied")
		}
		sent = append(sent, n)
		return nil
	}
	if _, err := c.Run(context.Background()); err == nil {
		t.Fatal("send error swallowed")
	}
	fail = false
	if n, _ := c.Run(context.Background()); n != 1 {
		t.Fatalf("retry n=%d", n)
	}
}
