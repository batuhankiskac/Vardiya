package programs

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The page opened a month before the estimated date and the user was told.
func TestBughuntR10AEarlyOpeningAnnouncedAgain(t *testing.T) {
	ctx := context.Background()
	now, page := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC), `<a href="/apply">Başvur</a>`
	c, sent := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", StartMonth: 10, EndMonth: 11, Source: SourceUser}, &now, &page)
	for range 40 {
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := c.SendReminders(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	live := false
	for _, s := range *sent {
		live = live || strings.Contains(s, "program:live")
		if live && strings.Contains(s, "program:open") {
			t.Errorf("the open program was announced again: %v", *sent)
		}
	}
}
