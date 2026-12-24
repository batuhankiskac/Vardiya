package programs

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// An opening seen while nothing could be shown (quiet hours) is announced by
// the next reminders, once, without reading the page again.
func TestBughuntR34COpeningSeenInQuietHours(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	now := time.Date(2027, 3, 2, 3, 0, 0, 0, time.UTC)
	id, err := r.Add(ctx, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	marked, sent := map[string]bool{}, 0
	c := &Checker{Repo: r,
		Notified:     func(_ context.Context, k string) (bool, error) { return marked[k], nil },
		MarkNotified: func(_ context.Context, k string, _ time.Time) error { marked[k] = true; return nil },
		Fetch:        func(context.Context, string) (string, error) { return `<a href="/apply">Başvur</a>`, nil },
		Now:          func() time.Time { return now },
	}
	if _, err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	c.Send = func(tracker.Notice) error { sent++; return nil }
	for range 3 {
		now = now.Add(5 * time.Hour)
		if _, err := c.SendReminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if sent != 1 {
		t.Errorf("opening announced %d times in the hours after, want 1", sent)
	}
}
