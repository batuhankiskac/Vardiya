package programs

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The page opened before the estimated date and "Başvurular açık" was sent. After
// that no reminder may say that it is still to open.
func TestR62BLeadAfterSeenOpen(t *testing.T) {
	for _, c := range []struct {
		name, page string
		lead       bool // a lead reminder is right
	}{
		{"control: page says nothing", `<h1>Staj</h1>`, true},
		{"page has opened", `<a href="/apply">Başvur</a>`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			now, page := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC), c.page
			ch, sent := r9cChecker(t, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", StartMonth: 10, EndMonth: 11, Source: SourceUser}, &now, &page)
			for now.Before(time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)) {
				if _, err := ch.Run(ctx); err != nil {
					t.Fatal(err)
				}
				if _, err := ch.SendReminders(ctx); err != nil {
					t.Fatal(err)
				}
				now = now.Add(24 * time.Hour)
			}
			all := strings.Join(*sent, "\n")
			if strings.Contains(all, "program:live") == c.lead {
				t.Fatalf("setup: %s", all)
			}
			if got := strings.Contains(all, "program:lead"); got != c.lead {
				t.Errorf("lead reminder = %v, want %v:\n%s", got, c.lead, all)
			}
		})
	}
}

// Many programmes are only called "Yaz Stajı Programı" (Garanti BBVA Teknoloji in the
// shipped list). Their posting, with the year in the title, is not linked.
func TestR62BLinkOfPlainName(t *testing.T) {
	g := Program{Company: "Garanti BBVA Teknoloji", Name: "Yaz Stajı Programı", Type: TypeSummer}
	for title, want := range map[string]bool{
		"Yaz Stajı Programı":        true, // control
		"Yaz Stajı Programı 2027":   true,
		"2027 Yaz Stajı Programı":   true,
		"Yazılım Geliştirici":       false, // control
		"Uzun Dönem Staj Programı":  false, // control
		"Kıdemli Yazılım Mühendisi": false, // control
	} {
		_, s, ok := BestMatch([]Program{g}, g.Company, title)
		if ok != want {
			t.Errorf("%q: linked=%v (%.2f), want %v", title, ok, s, want)
		}
	}
}
