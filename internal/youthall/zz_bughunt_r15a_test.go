package youthall

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func r15crawler(t *testing.T) (*fakeSite, *Crawler) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	site := newFakeSite(t)
	return site, &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL}
}

// Every page of the run is a maintenance page: the source must not be green.
func TestBughuntR15AAllPagesWithoutDataIsGreen(t *testing.T) {
	site, c := r15crawler(t)
	for i := range 3 {
		p := fmt.Sprintf("/tr/ornek/staj_%d/", i)
		site.jobs[p], site.pages[p] = "2026-12-12T22:24:28+03:00", r14Maintenance
	}
	res, err := c.Run(context.Background())
	if err == nil && res.LastError == "" {
		t.Errorf("3 of 3 pages carried no job data, reported as a clean run: %+v", res)
	}
}

// Pages that never carry data take all slots on every run.
func TestBughuntR15AStarvation(t *testing.T) {
	site, c := r15crawler(t)
	c.MaxPages = 2
	for i := range 2 {
		p := fmt.Sprintf("/tr/ornek/staj_%d/", i)
		site.jobs[p], site.pages[p] = "2026-12-12T22:24:28+03:00", r14Maintenance
	}
	const a = "/tr/Shell/it-infrastructure-internship_1330/"
	site.jobs[a], site.pages[a] = "2026-12-11T22:24:28+03:00", fixture(t, "job_shell.html")
	for range 5 {
		if _, err := c.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if site.hits[a] == 0 {
		t.Errorf("real posting never read in 5 runs")
	}
}
