package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
	"github.com/batuhankiskac/vardiya/internal/youthall"
)

// Youthall jobs go through the same inbox, extraction and protection rules:
// JSON-LD fields survive an LLM extraction that disagrees with them.
func TestYouthallJobsShareTheInbox(t *testing.T) {
	w := newWorld(t)
	page, err := os.ReadFile(filepath.Join("..", "youthall", "testdata", "job_shell.html"))
	if err != nil {
		t.Fatal(err)
	}
	const path = "/tr/Shell/it-infrastructure-internship_1330/"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(rw, "User-agent: *\nAllow: /\n")
		case "/sitemap.xml":
			fmt.Fprint(rw, `<sitemapindex><sitemap><loc>https://www.youthall.com/sitemap.tr-jobs.xml</loc></sitemap><sitemap><loc>https://www.youthall.com/sitemap.tr-talent_programs.xml</loc></sitemap></sitemapindex>`)
		case "/sitemap.tr-talent_programs.xml":
			fmt.Fprint(rw, `<urlset></urlset>`)
		case "/sitemap.tr-jobs.xml":
			fmt.Fprintf(rw, `<urlset><url><loc>%s%s</loc><lastmod>2026-12-11T22:24:28+03:00</lastmod></url></urlset>`, srv.URL, path)
		case path:
			rw.Write(page)
		default:
			http.NotFound(rw, r)
		}
	}))
	defer srv.Close()
	c := &youthall.Crawler{Store: w.st, Fetcher: webfetch.New(srv.Client()), Base: srv.URL, Now: w.now}
	res, err := c.Run(ctx)
	if err != nil || res.NewJobs != 1 || res.Errors != 0 {
		t.Fatalf("crawl: %+v %v", res, err)
	}
	j := w.jobByTitle("IT Infrastructure Internship")
	if j.Source != model.ATSYouthall || j.FieldSrc["deadline"] != "jsonld" || j.DeadlineAt == "" {
		t.Fatalf("job: %+v", j)
	}
	deadline := j.DeadlineAt
	// The model claims a different deadline; evidence is present in the text? Either way JSON-LD wins.
	w.prov.set("job_extraction", func(n int, r llm.Request) (string, error) {
		return `{"employment_type":"internship","remote":"unknown","city":null,"country":null,"deadline":"2026-12-31","language":"en",
		"role_category":"software","seniority":"unknown","skills_required":["Linux"],"skills_nice":[],
		"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},
		"summary_tr":"Altyapı stajı.","salary_text":null,"evidence":[{"field":"deadline","quote":"31.12.2026"}]}`, nil
	})
	if _, err := w.pipe.EnqueueExtraction(ctx, []int64{j.ID}, true, 0); err != nil {
		t.Fatal(err)
	}
	w.runQueue(10 * time.Second)
	got, _ := w.st.GetJob(ctx, j.ID)
	if got.DeadlineAt != deadline || got.ExtractionStatus != model.ExtractionDone || got.Summary == "" {
		t.Errorf("deadline %q -> %q status=%s", deadline, got.DeadlineAt, got.ExtractionStatus)
	}
	// Youthall never closes via the board logic: a collector run leaves it open.
	w.fetchAll()
	if after, _ := w.st.GetJob(ctx, j.ID); after.Closed {
		t.Error("a collector run closed a Youthall job")
	}
}
