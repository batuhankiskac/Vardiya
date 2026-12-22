package programs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/tracker"
)

func TestBughuntR6bOpenOnlyWindowStaysOpen(t *testing.T) {
	p := Program{Windows: []Window{{Year: 2027, Open: "2027-03-01", Confidence: Verified}}}
	now := time.Date(2027, 3, 2, 10, 0, 0, 0, time.UTC)
	w := NextWindow(p, now)
	if w.Year != 2027 || w.StateAt(now) != StateOpen {
		t.Errorf("day after opening: window %+v state %s", w, w.StateAt(now))
	}
}

func TestBughuntR6bFailedOpenNoticeIsRetried(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	now := time.Date(2027, 3, 2, 10, 0, 0, 0, time.UTC)
	id, err := r.Add(ctx, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	calls, sent := 0, 0
	marked := map[string]bool{}
	c := &Checker{Repo: r,
		Notified:     func(_ context.Context, k string) (bool, error) { return marked[k], nil },
		MarkNotified: func(_ context.Context, k string, _ time.Time) error { marked[k] = true; return nil },
		Fetch:        func(context.Context, string) (string, error) { return `<a href="/apply">Başvur</a>`, nil },
		Send: func(tracker.Notice) error {
			calls++
			if calls == 1 {
				return errors.New("notifications not authorized yet")
			}
			sent++
			return nil
		},
		Now: func() time.Time { return now },
	}
	for day := 0; day < 3; day++ {
		if _, err := c.SendReminders(ctx); err != nil {
			t.Log(err)
		}
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	if sent == 0 {
		t.Errorf("program is open but no notice was ever delivered (%d attempts)", calls)
	}
}

// The only known window is next year's: it must show before New Year.
func TestBughuntR6bOnlyNextYearKnown(t *testing.T) {
	p := Program{Windows: []Window{{Year: 2027, Open: "2027-02-10", Close: "2027-03-10", Confidence: Verified}}}
	if w := NextWindow(p, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)); w.Year != 2027 {
		t.Errorf("window = %+v", w)
	}
}
