package programs

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// An opening announced at home is not announced again after the computer moved
// to another time zone.
func TestBughuntR47OpeningAndTimeZone(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	home := time.FixedZone("Istanbul", 3*3600)
	now := time.Date(2027, 3, 2, 1, 0, 0, 0, home)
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
		Send:         func(tracker.Notice) error { sent++; return nil },
		Fetch:        func(context.Context, string) (string, error) { return `<a href="/apply">Başvur</a>`, nil },
		Now:          func() time.Time { return now },
	}
	if _, err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Fatalf("announced %d times at home, want 1", sent)
	}
	now = now.Add(30 * time.Hour).In(time.FixedZone("Berlin", 3600)) // a trip
	if _, err := c.SendReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Errorf("the same opening was announced %d times, want 1", sent)
	}
}
