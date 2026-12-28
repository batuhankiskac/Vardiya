package programs

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The dates the user typed are over, the button went away and comes back for the next
// round. The page offers to apply today: that is a new opening, however short the gap.
func TestR64AOpenAgainAfterAShortGap(t *testing.T) {
	const button, silent, closed = `<a href="/apply">Başvur</a>`, `<h1>Staj</h1>`, `<p>Başvurular sona erdi.</p>`
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name   string
		gap    string // what the page shows after the closing day
		back   time.Time
		open   bool
		notice int
	}{
		{"control: the page never offers again", silent, time.Time{}, false, 1},
		{"control: said to be closed in between", closed, day(2027, 1, 8), true, 2},
		{"control: 40 days of silence", silent, day(2027, 1, 31), true, 2},
		{"19 days of silence", silent, day(2027, 1, 8), true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			now, page := day(2026, 12, 1), button
			ch, sent := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeLong, URL: "https://example.com/p", Source: SourceUser}, &now, &page)
			ps, _ := ch.Repo.List(ctx)
			if err := ch.Repo.SetWindow(ctx, ps[0].ID, Window{Year: 2026, Open: "2026-12-01", Close: "2026-12-20"}); err != nil {
				t.Fatal(err)
			}
			for now.Before(day(2027, 2, 3)) {
				switch {
				case !c.back.IsZero() && !now.Before(c.back):
					page = button
				case now.After(day(2026, 12, 21)) || now.Equal(day(2026, 12, 21)):
					page = c.gap
				}
				if _, err := ch.Run(ctx); err != nil {
					t.Fatal(err)
				}
				now = now.Add(24 * time.Hour)
			}
			items, _ := ch.Repo.TrackedPrograms(ctx)
			if got := SeenOpen(items[0].Program, items[0].Tracking, now); got != c.open {
				t.Errorf("open = %v, want %v (%+v)", got, c.open, items[0].Tracking)
			}
			n := 0
			for _, s := range *sent {
				if strings.Contains(s, "program:live:") {
					n++
				}
			}
			if n != c.notice {
				t.Errorf("%d notices of an opening, want %d: %v", n, c.notice, *sent)
			}
		})
	}
}
