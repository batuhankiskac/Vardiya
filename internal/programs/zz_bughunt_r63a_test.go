package programs

import (
	"context"
	"testing"
	"time"
)

// The live check of today finds the application button, and the app must say "open". The
// stored status never leaves "open" when a page only drops its button, so changed_at stays
// that of the season before, and SeenOpen says no for the whole new season.
func TestR63AOpenToday(t *testing.T) {
	const button, silent, closed = `<a href="/apply">Başvur</a>`, `<h1>Staj</h1>`, `<p>Başvurular sona erdi.</p>`
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }
	type phase struct {
		until time.Time
		page  string
	}
	for _, c := range []struct {
		name   string
		phases []phase
		want   bool
	}{
		{"control: first season", []phase{{day(2026, 3, 10), button}}, true},
		{"control: the page of last season says nothing", []phase{{day(2026, 3, 20), button}, {day(2027, 3, 10), silent}}, false},
		{"control: closed in between", []phase{{day(2026, 3, 20), button}, {day(2027, 3, 1), closed}, {day(2027, 3, 10), button}}, true},
		{"the button came back in the next season", []phase{{day(2026, 3, 20), button}, {day(2027, 3, 1), silent}, {day(2027, 3, 10), button}}, true},
		{"the button is still there three months later", []phase{{day(2026, 6, 15), button}}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			now, page := day(2026, 3, 2), ""
			p := Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", StartMonth: 3, EndMonth: 3, Source: SourceUser}
			ch, _ := r9cChecker(t, p, &now, &page)
			for _, ph := range c.phases {
				page = ph.page
				for now.Before(ph.until) {
					now = now.Add(24 * time.Hour)
					if _, err := ch.Run(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
			items, err := ch.Repo.TrackedPrograms(ctx)
			if err != nil || len(items) != 1 {
				t.Fatal(err, items)
			}
			if err := ch.CheckOne(ctx, items[0]); err != nil { // "Check now"
				t.Fatal(err)
			}
			items, _ = ch.Repo.TrackedPrograms(ctx)
			if got := SeenOpen(items[0].Program, items[0].Tracking, now); got != c.want {
				t.Errorf("on %s: open = %v, want %v (%+v)", now.Format(DateLayout), got, c.want, items[0].Tracking)
			}
		})
	}
}
