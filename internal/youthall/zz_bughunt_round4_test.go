package youthall

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// A 200 maintenance page instead of the sitemaps must not close jobs.
func TestBughuntCO2(t *testing.T) {
	broken := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		if broken {
			w.Write([]byte("<html><body>Bakim calismasi</body></html>"))
			return
		}
		switch r.URL.Path {
		case "/sitemap.tr-jobs.xml":
			w.Write([]byte("<urlset><url><loc>" + srv.URL + "/ilan/1</loc><lastmod>2026-12-01</lastmod></url></urlset>"))
		case "/sitemap.tr-talent_programs.xml":
			w.Write([]byte("<urlset></urlset>"))
		case "/ilan/1":
			w.Write([]byte(`<html><head><script type="application/ld+json">{"@type":"JobPosting","title":"Stajyer","hiringOrganization":{"name":"Ornek AS"}}</script></head><body><h1>Stajyer</h1></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "y.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	run := func() Result {
		c := &Crawler{Store: st, Base: srv.URL, Fetcher: webfetch.New(srv.Client()), Now: func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }}
		res, err := c.Run(ctx)
		t.Logf("run: %+v err=%v", res, err)
		return res
	}
	open := func() int {
		l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return l.Total
	}
	run()
	if open() != 1 {
		t.Fatalf("setup: open=%d", open())
	}
	broken = true
	res := run()
	afterBroken := open()
	broken = false
	run()
	if afterBroken != 1 || open() != 1 {
		t.Errorf("maintenance page closed jobs: closed=%d open after broken=%d, after recovery=%d", res.Closed, afterBroken, open())
	}
}
