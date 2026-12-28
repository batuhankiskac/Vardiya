package youthall

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// From R79B-1: the crawler reads a page again only when its lastmod changes, so last_seen_at
// stays at the first read although every run finds the page in the sitemap.
func TestR80AProgramStillInSitemap(t *testing.T) {
	const page = "/tr/yetenek-programlari/henkel-step-up-program"
	start := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name        string
		days        int
		listed      bool // still in the sitemap
		stale, open bool
	}{
		{"70 days in the sitemap", 70, true, false, true},
		{"control: 50 days in the sitemap", 50, true, false, true},
		{"control: gone from the sitemap", 70, false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			site := newFakeSite(t)
			site.programs[page] = "2026-09-03T13:20:24+03:00"
			site.programs["/tr/yetenek-programlari/other"] = "2026-09-03T13:20:24+03:00"
			site.pages[page] = fixture(t, "program_henkel.html")
			now := start
			cr := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL, Now: func() time.Time { return now }}
			for d := 0; d <= c.days; d += 10 { // a refresh every ten days, the last one today
				now = start.AddDate(0, 0, d)
				if d == c.days && !c.listed {
					delete(site.programs, page)
				}
				if _, err := cr.Run(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := qualityscan.Run(ctx, st, now); err != nil {
				t.Fatal(err)
			}
			l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true, HideStale: true}, model.Page{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			var flag string
			_ = st.DB().QueryRow(`SELECT code || ': ' || detail FROM job_flags WHERE code = 'stale'`).Scan(&flag)
			var closed bool
			var posted, seen string
			if err := st.DB().QueryRow(`SELECT closed, posted_at, last_seen_at FROM jobs`).Scan(&closed, &posted, &seen); err != nil {
				t.Fatal(err)
			}
			t.Logf("posted %q last seen %q closed %v flag %q", posted, seen, closed, flag)
			if closed == c.open || (flag != "") != c.stale || (len(l.Items) == 1) != c.open {
				t.Errorf("closed %v, flag %q, %d in the list; the last run found the page in the sitemap: %v", closed, flag, len(l.Items), c.listed)
			}
		})
	}
}
