package programs

import (
	"context"
	"testing"
	"time"
)

// A check saved while the clock was wrong stopped the checks until that date.
func TestBughuntR32CCheckedInTheFuture(t *testing.T) {
	now := time.Date(2027, 6, 1, 10, 0, 0, 0, time.UTC)
	page := "<p>Başvurular yakında.</p>"
	c, _ := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, &now, &page)
	for i, want := range []int{1, 0, 1, 0} {
		if i == 2 {
			now = now.AddDate(0, -3, 0) // the clock is set right
		}
		if n, err := c.Run(context.Background()); n != want || err != nil {
			t.Errorf("run %d: %d pages, want %d %v", i, n, want, err)
		}
	}
}
