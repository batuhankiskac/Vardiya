package youthall

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// A stored job whose changed page once fails to load, then leaves the sitemap.
func TestBughuntR10BFailedRefreshThenRemoved(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	site := newFakeSite(t)
	const a, b = "/tr/Shell/it-infrastructure-internship_1330/", "/tr/carrefoursa/uzun-donem-insan-kaynaklari-stajyeri_4/"
	site.jobs[a], site.jobs[b] = "2026-12-11T22:24:28+03:00", "2026-12-11T22:24:28+03:00"
	site.pages[a], site.pages[b] = fixture(t, "job_shell.html"), fixture(t, "job_carrefoursa.html")
	c := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL}
	ctx := context.Background()
	run := func() {
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	run()
	site.jobs[a] = "2026-12-12T00:00:00+03:00"
	site.pages[a] = "<html><body></body></html>" // a broken answer once
	run()
	delete(site.jobs, a)
	delete(site.pages, a)
	run()
	run()
	open, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if open.Total != 1 {
		t.Errorf("open jobs = %d, want 1: the removed posting stays open for good", open.Total)
	}
}
