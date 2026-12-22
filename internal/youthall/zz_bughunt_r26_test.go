package youthall

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func r26Page(ld string) string {
	return `<html><body><script type="application/ld+json">` + ld + `</script><main>x</main></body></html>`
}

func TestBughuntR26LDEntities(t *testing.T) {
	raw, org, ok := BuildRawJob(r26Page(`{"@type":"JobPosting","title":"R&amp;D Engineer","hiringOrganization":{"name":"Procter &amp; Gamble"},
		"description":"&lt;p&gt;Go &amp;amp; SQL&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Docker&lt;/li&gt;&lt;/ul&gt;"}`), "https://x.com/1")
	if !ok {
		t.Fatal("no job")
	}
	j := collect.Normalize(companyFor(org), raw)
	if j.Title != "R&D Engineer" || j.Company != "Procter & Gamble" {
		t.Errorf("title %q, company %q, key %q", j.Title, j.Company, j.CanonicalKey)
	}
	if strings.Contains(j.DescriptionText, "<") {
		t.Errorf("tags shown as text: %q", j.DescriptionText)
	}
}

func TestBughuntR26LDRawNewline(t *testing.T) {
	if _, _, ok := BuildRawJob(r26Page("{\"@type\":\"JobPosting\",\"title\":\"Intern\",\"description\":\"Line one\nLine two\"}"), "https://x.com/1"); !ok {
		t.Error("posting with a line break inside a JSON string is not read")
	}
}

func TestBughuntR26ShortOutage404(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	site := newFakeSite(t)
	const p = "/tr/Shell/it-infrastructure-internship_1330/"
	site.jobs[p] = "2026-12-11"
	c := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL}
	_, _ = c.Run(ctx) // 404 once, the sitemap still lists the page
	site.pages[p] = fixture(t, "job_shell.html")
	_, _ = c.Run(ctx)
	_, _ = c.Run(ctx)
	l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if l.Total != 1 {
		t.Errorf("listed, online page never read again: %d jobs, %d requests", l.Total, site.hits[p])
	}
}
