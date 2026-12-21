package programs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/tracker"
)

func r9cChecker(t *testing.T, p Program, now *time.Time, page *string) (*Checker, *[]string) {
	t.Helper()
	ctx := context.Background()
	r := newRepo(t)
	id, err := r.Add(ctx, p, *now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Track(ctx, id, 14, *now); err != nil {
		t.Fatal(err)
	}
	marked, sent := map[string]bool{}, &[]string{}
	return &Checker{Repo: r,
		Notified:     func(_ context.Context, k string) (bool, error) { return marked[k], nil },
		MarkNotified: func(_ context.Context, k string, _ time.Time) error { marked[k] = true; return nil },
		Fetch:        func(context.Context, string) (string, error) { return *page, nil },
		Send:         func(n tracker.Notice) error { *sent = append(*sent, now.Format("2006-01-02 ")+n.Key); return nil },
		Now:          func() time.Time { return *now },
	}, sent
}

func TestBughuntR9COpenNoticeTwiceOverNewYear(t *testing.T) {
	now, page := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), `<a href="/apply">Başvur</a>`
	c, sent := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, &now, &page)
	for range 8 {
		if _, err := c.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	if len(*sent) != 1 {
		t.Errorf("one opening, %d notices: %v", len(*sent), *sent)
	}
}

func TestBughuntR9CNextSeasonOpeningIsAnnounced(t *testing.T) {
	ctx := context.Background()
	now, page := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC), `<a href="/apply">Başvur</a>`
	c, sent := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", StartMonth: 3, EndMonth: 3, Source: SourceUser}, &now, &page)
	day := func() {
		if _, err := c.SendReminders(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	day()
	// The season ends: the page drops its button and says nothing else.
	page = `<h1>Staj</h1>`
	for now.Before(time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)) {
		day()
	}
	page = `<a href="/apply">Başvur</a>`
	for range 5 {
		day()
	}
	for _, s := range *sent {
		if strings.HasPrefix(s, "2027-") && (strings.Contains(s, "program:live") || strings.Contains(s, "program:open")) {
			return
		}
	}
	t.Errorf("applications opened again in March 2027 but no 'open' notice was sent: %v", *sent)
}
