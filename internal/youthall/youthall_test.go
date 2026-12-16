package youthall

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseSitemapFixtures(t *testing.T) {
	jobs, err := parseSitemap([]byte(fixture(t, "sitemap_jobs.xml")))
	if err != nil || len(jobs) != 25 || !strings.Contains(jobs[0].Loc, "youthall.com") || jobs[0].Lastmod == "" {
		t.Fatalf("jobs: %d %v", len(jobs), err)
	}
	progs, err := parseSitemap([]byte(fixture(t, "sitemap_programs.xml")))
	if err != nil || len(progs) != 8 {
		t.Fatalf("programs: %d %v", len(progs), err)
	}
	idx, err := parseSitemap([]byte(fixture(t, "sitemap_index.xml")))
	if err != nil || len(idx) < 8 {
		t.Fatalf("index: %d %v", len(idx), err)
	}
	if got := rebase("https://www.youthall.com/sitemap.tr-jobs.xml", "http://127.0.0.1:1234"); got != "http://127.0.0.1:1234/sitemap.tr-jobs.xml" {
		t.Errorf("rebase = %q", got)
	}
}

func TestBuildRawJob_JobPosting(t *testing.T) {
	raw, org, ok := BuildRawJob(fixture(t, "job_shell.html"), "https://www.youthall.com/tr/Shell/it-infrastructure-internship_1330/", KindJob)
	if !ok || org != "Shell" {
		t.Fatalf("ok=%v org=%q", ok, org)
	}
	if raw.Title != "IT Infrastructure Internship" || raw.SourceID != "100000082" || raw.EmploymentHint != model.EmploymentInternship ||
		raw.CityHint != "İstanbul" || raw.CountryHint != "TR" || raw.PostedAt != "2026-11-17T00:00:00Z" ||
		raw.DeadlineAt != "2026-12-16T20:59:59Z" || !strings.Contains(raw.DescriptionHTML, "IT Infrastructure") {
		t.Errorf("raw = %+v", raw)
	}
	want := map[string]bool{"deadline": true, "employment_type": true, "city": true, "country": true}
	for _, f := range raw.Structured {
		delete(want, f)
	}
	if len(want) != 0 {
		t.Errorf("Structured missing %v (got %v)", want, raw.Structured)
	}
}

func TestBuildRawJob_Course(t *testing.T) {
	raw, org, ok := BuildRawJob(fixture(t, "program_henkel.html"), "https://www.youthall.com/tr/yetenek-programlari/henkel-step-up-program", KindProgram)
	if !ok || org != "Henkel" || raw.Title != "Step Up Program" || raw.SourceID != "program:henkel-step-up-program" {
		t.Fatalf("raw=%+v org=%q ok=%v", raw, org, ok)
	}
	if !strings.Contains(raw.LocationText, "İstanbul") || !strings.Contains(raw.DescriptionHTML, "12 months") {
		t.Errorf("raw = %+v", raw)
	}
	if _, _, ok := BuildRawJob("<html><body>nothing</body></html>", "https://x/y", KindJob); ok {
		t.Error("page without data must not produce a job")
	}
}

// fakeSite serves robots, a sitemap index and mutable sitemaps + pages.
type fakeSite struct {
	mu       sync.Mutex
	srv      *httptest.Server
	jobs     map[string]string // path -> lastmod
	programs map[string]string
	pages    map[string]string // path -> html
	hits     map[string]int
}

func newFakeSite(t *testing.T) *fakeSite {
	f := &fakeSite{jobs: map[string]string{}, programs: map[string]string{}, pages: map[string]string{}, hits: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hits[r.URL.Path]++
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nAllow: /\nDisallow: /crm/\n")
		case "/sitemap.xml":
			fmt.Fprintf(w, `<sitemapindex><sitemap><loc>https://www.youthall.com/sitemap.tr-jobs.xml</loc></sitemap><sitemap><loc>https://www.youthall.com/sitemap.tr-talent_programs.xml</loc></sitemap></sitemapindex>`)
		case "/sitemap.tr-jobs.xml":
			f.writeSitemap(w, f.jobs)
		case "/sitemap.tr-talent_programs.xml":
			f.writeSitemap(w, f.programs)
		default:
			if p, ok := f.pages[r.URL.Path]; ok {
				fmt.Fprint(w, p)
				return
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSite) writeSitemap(w http.ResponseWriter, m map[string]string) {
	fmt.Fprint(w, `<urlset>`)
	for p, lm := range m {
		fmt.Fprintf(w, `<url><loc>%s%s</loc><lastmod>%s</lastmod></url>`, f.srv.URL, p, lm)
	}
	fmt.Fprint(w, `</urlset>`)
}

func TestCrawler_IncrementalRun(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	site := newFakeSite(t)
	site.jobs["/tr/Shell/it-infrastructure-internship_1330/"] = "2026-12-11T22:24:28+03:00"
	site.jobs["/tr/carrefoursa/uzun-donem-insan-kaynaklari-stajyeri_4/"] = "2026-12-13T10:57:14+03:00"
	site.programs["/tr/yetenek-programlari/henkel-step-up-program"] = "2026-09-03T13:20:24+03:00"
	site.programs["/tr/yetenek-programlari/henkel-step-up-program/degerlendirmeler"] = "2026-09-03T13:20:24+03:00"
	site.pages["/tr/Shell/it-infrastructure-internship_1330/"] = fixture(t, "job_shell.html")
	site.pages["/tr/carrefoursa/uzun-donem-insan-kaynaklari-stajyeri_4/"] = fixture(t, "job_carrefoursa.html")
	site.pages["/tr/yetenek-programlari/henkel-step-up-program"] = fixture(t, "program_henkel.html")

	c := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL, Now: func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) }}
	ctx := context.Background()

	res, err := c.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Discovered != 3 || res.Fetched != 3 || res.NewJobs != 3 || res.Errors != 0 {
		t.Fatalf("first run: %+v", res)
	}
	list, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil || list.Total != 3 {
		t.Fatalf("jobs: %d %v", list.Total, err)
	}
	var shell model.Job
	for _, it := range list.Items {
		if it.Company == "Shell" {
			shell, _ = st.GetJob(ctx, it.ID)
		}
	}
	if shell.Source != model.ATSYouthall || shell.EmploymentType != model.EmploymentInternship || shell.City != "İstanbul" ||
		shell.DeadlineAt != "2026-12-16T20:59:59Z" || shell.FieldSrc["deadline"] != "jsonld" || shell.RoleCategory != "devops-cloud" {
		t.Errorf("shell = %+v", shell)
	}
	if site.hits["/tr/yetenek-programlari/henkel-step-up-program/degerlendirmeler"] != 0 {
		t.Error("reviews pages must not be fetched")
	}

	// Second run with nothing changed: no page fetches at all.
	before := len(site.hits)
	_ = before
	pageHits := site.hits["/tr/Shell/it-infrastructure-internship_1330/"]
	res, err = c.Run(ctx)
	if err != nil || res.Fetched != 0 || res.Pending != 0 {
		t.Fatalf("second run: %+v %v", res, err)
	}
	if site.hits["/tr/Shell/it-infrastructure-internship_1330/"] != pageHits {
		t.Error("unchanged page was fetched again")
	}

	// A changed lastmod refetches exactly that page; a removed URL closes its job.
	site.jobs["/tr/Shell/it-infrastructure-internship_1330/"] = "2026-12-15T00:00:00+03:00"
	delete(site.jobs, "/tr/carrefoursa/uzun-donem-insan-kaynaklari-stajyeri_4/")
	res, err = c.Run(ctx)
	if err != nil || res.Fetched != 1 || res.Closed != 1 {
		t.Fatalf("third run: %+v %v", res, err)
	}
	open, _ := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if open.Total != 2 {
		t.Errorf("open jobs = %d, want 2", open.Total)
	}

	// MaxPages caps the work of a run; the rest stays pending.
	site.jobs["/tr/Shell/it-infrastructure-internship_1330/"] = "2026-12-16T00:00:00+03:00"
	site.programs["/tr/yetenek-programlari/henkel-step-up-program"] = "2026-12-16T00:00:00+03:00"
	c.MaxPages = 1
	res, _ = c.Run(ctx)
	if res.Fetched != 1 || res.Pending != 2 {
		t.Errorf("capped run: %+v", res)
	}

	info, err := st.SourceRun(ctx, Source)
	if err != nil || info.LastRunAt == "" || info.Jobs != 3 {
		t.Errorf("source run info = %+v %v", info, err)
	}
}

func TestCrawler_RespectsRobots(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	site := newFakeSite(t)
	site.jobs["/crm/secret"] = "2026-12-11T00:00:00+03:00"
	site.pages["/crm/secret"] = fixture(t, "job_shell.html")
	c := &Crawler{Store: st, Fetcher: webfetch.New(site.srv.Client()), Base: site.srv.URL}
	res, err := c.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if site.hits["/crm/secret"] != 0 || res.Errors != 1 {
		t.Errorf("disallowed page fetched: hits=%d res=%+v", site.hits["/crm/secret"], res)
	}
}
