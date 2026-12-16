package e2e

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// seedJobs stores n generic open jobs with descriptions long enough to extract.
func seedJobs(t *testing.T, st *store.Store, n int, desc string) []int64 {
	t.Helper()
	var js []model.Job
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("seed-%03d", i)
		js = append(js, model.Job{CanonicalKey: "acme|" + id + "|istanbul", Source: model.ATSLever, SourceID: id, URL: "https://x/" + id,
			Title: "Go Intern " + id, Company: "Acme", CompanySlug: "acme", City: "İstanbul", Country: "TR", LocationText: "İstanbul",
			EmploymentType: model.EmploymentInternship, Remote: model.RemoteOnsite, RoleCategory: "software",
			DescriptionText: desc + " " + id, Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", js)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

const goDesc = "We are looking for a Go backend intern to work on REST services with PostgreSQL. Go is a must, Docker is a plus."

// Queue, collector, matcher and readers hammering the same SQLite store; the
// value of this test is mostly under -race.
func TestConcurrentFetchExtractMatch(t *testing.T) {
	w := newWorld(t)
	w.site.set(&w.site.remotive, remotiveJSON)
	seeded := seedJobs(t, w.st, 40, goDesc)

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := w.pipe.Start(cctx); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pipe.EnqueueExtraction(ctx, seeded, false, 0); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	run := func(f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				errs <- err
			}
		}()
	}
	for i := 0; i < 3; i++ {
		run(func() error {
			_, err := w.coll.FetchAll(ctx)
			if errors.Is(err, collect.ErrBusy) {
				return nil
			}
			return err
		})
	}
	for i := 0; i < 2; i++ {
		run(func() error {
			_, err := w.match.Execute(ctx, match.RunRequest{IDs: seeded})
			return err
		})
	}
	run(func() error {
		for i := 0; i < 30; i++ {
			if _, err := w.st.ListJobs(ctx, model.JobFilter{Query: "go intern", Sort: "match"}, model.Page{Limit: 50}); err != nil {
				return err
			}
			w.pipe.Progress(ctx)
		}
		return nil
	})
	run(func() error {
		_, err := w.pipe.EnqueueFiltered(ctx, model.JobFilter{}, false, 500)
		return err
	})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	waitFor(t, 20*time.Second, "queue drained", func() bool {
		p, r, _, _, _ := w.st.QueueCounts(ctx, pipeline.KindExtract)
		return p+r == 0
	})
	// Every job that was queued ended up extracted, none stuck in "queued".
	for _, it := range w.list(model.JobFilter{}).Items {
		if it.ExtractionStatus == model.ExtractionQueued {
			t.Errorf("%q stuck in queued", it.Title)
		}
	}
	if _, _, _, failed, _ := w.st.QueueCounts(ctx, pipeline.KindExtract); failed != 0 {
		t.Errorf("%d queue items failed", failed)
	}
}

// A process that dies mid-queue leaves items "running"; the next start resumes
// them and nothing is extracted twice (the LLM cache + done state).
func TestQueueRestartResumes(t *testing.T) {
	w := newWorld(t)
	ids := seedJobs(t, w.st, 12, goDesc)
	var started atomic.Int32
	w.prov.set("job_extraction", func(n int, r llm.Request) (string, error) {
		started.Add(1)
		time.Sleep(60 * time.Millisecond) // simulate a slow model
		return extractAnswer(n, r)
	})
	c1, kill := context.WithCancel(ctx)
	if _, err := w.pipe.EnqueueExtraction(ctx, ids, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := w.pipe.Start(c1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "some work started", func() bool { return started.Load() >= 3 })
	kill() // "crash": workers stop, claimed items stay running
	time.Sleep(200 * time.Millisecond)
	p, r, d, _, _ := w.st.QueueCounts(ctx, pipeline.KindExtract)
	if p+r+d != len(ids) {
		t.Fatalf("queue lost items: pending=%d running=%d done=%d", p, r, d)
	}
	if p+r == 0 {
		t.Skip("the first run finished everything before the kill")
	}

	// "Restart": a fresh pipeline over the same database.
	p2 := pipeline.New(w.st, w.llm)
	p2.RetryDelay = time.Millisecond
	p2.Workers = 3
	c2, stop := context.WithCancel(ctx)
	defer stop()
	if err := p2.Start(c2); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 15*time.Second, "resumed queue drained", func() bool {
		p, r, _, _, _ := w.st.QueueCounts(ctx, pipeline.KindExtract)
		return p+r == 0
	})
	for _, it := range w.list(model.JobFilter{}).Items {
		if it.ExtractionStatus != model.ExtractionDone {
			t.Errorf("%q status %q after resume", it.Title, it.ExtractionStatus)
		}
	}
}

func TestProviderRetryPaths(t *testing.T) {
	cases := []struct {
		name      string
		fn        func(n int, r llm.Request) (string, error)
		wantDone  bool
		wantCalls int // provider calls for one job, -1 = don't care
	}{
		{"429 then ok (Retry-After honoured, no sleeping)", func(n int, r llm.Request) (string, error) {
			if n < 3 {
				return "", &llm.APIError{Status: 429, Message: "slow down", RetryAfter: 2 * time.Second}
			}
			return extractAnswer(n, r)
		}, true, 3},
		{"timeout then ok", func(n int, r llm.Request) (string, error) {
			if n == 1 {
				return "", context.DeadlineExceeded
			}
			return extractAnswer(n, r)
		}, true, 2},
		{"401 is permanent: one call, item failed", func(n int, r llm.Request) (string, error) {
			return "", llm.Permanent(&llm.APIError{Status: 401, Message: "bad key"})
		}, false, 1},
		{"persistent 500 exhausts retries", func(n int, r llm.Request) (string, error) {
			return "", &llm.APIError{Status: 500, Message: "down"}
		}, false, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			ids := seedJobs(t, w.st, 1, goDesc)
			w.prov.set("job_extraction", c.fn)
			if _, err := w.pipe.EnqueueExtraction(ctx, ids, false, 0); err != nil {
				t.Fatal(err)
			}
			w.runQueue(15 * time.Second)
			j, _ := w.st.GetJob(ctx, ids[0])
			if c.wantDone != (j.ExtractionStatus == model.ExtractionDone) {
				t.Errorf("status = %q err=%q", j.ExtractionStatus, j.ExtractionError)
			}
			if !c.wantDone && (j.ExtractionStatus != model.ExtractionFailed || j.ExtractionError == "") {
				t.Errorf("a failed item must say why: %q %q", j.ExtractionStatus, j.ExtractionError)
			}
			if c.wantCalls >= 0 && w.prov.calls("job_extraction") != c.wantCalls {
				t.Errorf("provider calls = %d, want %d", w.prov.calls("job_extraction"), c.wantCalls)
			}
		})
	}
}

func TestMalformedLLMJSON(t *testing.T) {
	good := func() string { s, _ := extractAnswer(0, llm.Request{User: goDesc}); return s }
	cases := []struct {
		name  string
		fn    func(n int) string
		done  bool
		calls int
	}{
		{"fenced with prose", func(int) string { return "Sure! Here you go:\n```json\n" + good() + "\n```\nHope it helps." }, true, 1},
		{"trailing commas", func(int) string {
			return strings.Replace(good(), `"summary_tr"`, `"x_unused":0,"summary_tr"`, 0)[:len(good())-1] + ",}"
		}, true, 1},
		{"garbage then valid on repair", func(n int) string {
			if n == 1 {
				return "I cannot comply {not json"
			}
			return good()
		}, true, 2},
		{"schema violation then valid on repair", func(n int) string {
			if n == 1 {
				return strings.Replace(good(), `"employment_type":"internship"`, `"employment_type":"banana"`, 1)
			}
			return good()
		}, true, 2},
		{"always garbage: fails permanently after one repair", func(int) string { return "nope" }, false, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			ids := seedJobs(t, w.st, 1, goDesc)
			w.prov.set("job_extraction", func(n int, r llm.Request) (string, error) { return c.fn(n), nil })
			if _, err := w.pipe.EnqueueExtraction(ctx, ids, false, 0); err != nil {
				t.Fatal(err)
			}
			w.runQueue(10 * time.Second)
			j, _ := w.st.GetJob(ctx, ids[0])
			if c.done != (j.ExtractionStatus == model.ExtractionDone) {
				t.Errorf("status=%q err=%q", j.ExtractionStatus, j.ExtractionError)
			}
			if got := w.prov.calls("job_extraction"); got != c.calls {
				t.Errorf("calls = %d, want %d", got, c.calls)
			}
		})
	}
}

// Very long descriptions must be collected, indexed and searchable, and the
// extraction prompt must stay bounded.
func TestVeryLongDescription(t *testing.T) {
	w := newWorld(t)
	huge := strings.Repeat("<p>Go ve PostgreSQL ile çalışan, üretken bir stajyer arıyoruz. ŞİRKET kültürü önemlidir.</p>", 40000) // ~3.5 MB
	needle := "<p>benzersizsözcük</p>"
	w.site.set(&w.site.remotive, `{"jobs":[{"id":777,"url":"https://remotive.com/x/777","title":"Go Backend Intern","company_name":"Orbit Labs",
	"category":"Software Development","tags":["go"],"job_type":"internship","publication_date":"2026-12-11T10:00:00",
	"candidate_required_location":"Worldwide","salary":"","description":`+mustJSON(t, huge+needle)+`}]}`)
	start := time.Now()
	if p, err := w.coll.FetchCompanies(ctx, "remotive"); err != nil || p.Failed != 0 {
		t.Fatalf("fetch: %+v %v", p, err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("collecting one 3.5 MB posting took %s", d)
	}
	j := w.jobByTitle("Go Backend Intern")
	if len(j.DescriptionText) < 100000 {
		t.Fatalf("description truncated unexpectedly: %d", len(j.DescriptionText))
	}
	if got := w.list(model.JobFilter{Query: "benzersizsözcük"}).Total; got != 1 {
		t.Errorf("search in the tail of a huge description: %d", got)
	}
	var prompt int
	w.prov.set("job_extraction", func(n int, r llm.Request) (string, error) { prompt = len(r.User); return extractAnswer(n, r) })
	if _, err := w.pipe.EnqueueExtraction(ctx, []int64{j.ID}, false, 0); err != nil {
		t.Fatal(err)
	}
	w.runQueue(10 * time.Second)
	if prompt == 0 || prompt > 40000 {
		t.Errorf("extraction prompt is %d bytes", prompt)
	}
}

// Turkish letters fold the same way in dedup keys, the FTS index and queries.
func TestTurkishFoldingInSearch(t *testing.T) {
	w := newWorld(t)
	co := model.Company{Slug: "tr", Name: "Acme", ATS: model.ATSLever, Board: "x"}
	type posting struct{ title, desc string }
	var js []model.Job
	for i, p := range []posting{
		{"ŞİRKET İÇİ Yazılım Mühendisi Stajyeri", "Çalışkan ÖĞRENCİ arıyoruz."},
		{"Işık Ölçüm Uzmanı", "Iğdır şubesinde çalışacak."},
		{"çağrı merkezi destek", "Şişli ofisinde, İSTANBUL yakasında."},
	} {
		js = append(js, collect.Normalize(co, sources.RawJob{SourceID: fmt.Sprint(i), URL: "https://x/" + fmt.Sprint(i), Title: p.title,
			LocationText: "İzmir", DescriptionHTML: "<p>" + p.desc + "</p>"}))
	}
	if _, err := w.st.ApplyFetch(ctx, "tr", "2026-12-16T10:00:00Z", js); err != nil {
		t.Fatal(err)
	}
	cases := map[string]int{
		"sirket": 1, "ŞİRKET": 1, "şirket": 1, "SIRKET": 1, "Şirket İçi": 1, "sirket ici": 1,
		"isik": 1, "IŞIK": 1, "ışık": 1, "ışık ölçüm": 1, "OLCUM": 1, "ÖLÇÜM": 1,
		"cagri": 1, "ÇAĞRI": 1, "çağrı": 1,
		"igdir": 1, "IĞDIR": 1, "ığdır": 1, "Iğdır": 1,
		"muhendisi": 1, "MÜHENDİSİ": 1, "mühendis": 1,
		"ogrenci": 1, "ÖĞRENCİ": 1, "öğrenci": 1,
		"sisli": 1, "ŞİŞLİ": 1, "istanbul": 1, "İSTANBUL": 1,
		"izmir": 3, "İZMİR": 3, "Izmir": 3,
		"yazilim mu": 1, "yazılım mü": 1,
		"zzz": 0,
	}
	for q, want := range cases {
		l, err := w.st.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Errorf("query %q: %v", q, err)
			continue
		}
		if l.Total != want {
			t.Errorf("query %q: %d results, want %d (%v)", q, l.Total, want, titles(l))
		}
	}
	// FTS operators and quotes in user input are inert and never an SQL error.
	for _, q := range []string{`"sirket" OR NEAR(`, `*`, `title:sirket`, `a"b`, `)(`, "  "} {
		if _, err := w.st.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{}); err != nil {
			t.Errorf("query %q: %v", q, err)
		}
	}
	// A different spelling of the same posting merges instead of duplicating.
	again := collect.Normalize(co, sources.RawJob{SourceID: "dup", URL: "https://x/dup", Title: "şirket içi yazılım mühendisi stajyeri", LocationText: "izmir"})
	if again.CanonicalKey != js[0].CanonicalKey {
		t.Errorf("canonical keys differ: %q vs %q", again.CanonicalKey, js[0].CanonicalKey)
	}
}

// A feed returning HTTP 5xx or a hanging server must not wedge the collector
// nor close jobs that are already stored.
func TestFetchErrorsKeepJobsOpen(t *testing.T) {
	w := newWorld(t)
	w.site.set(&w.site.remotive, remotiveJSON)
	w.fetchAll()
	before := w.list(model.JobFilter{HideClosed: true}).Total
	w.site.mu.Lock()
	w.site.fail["/"] = http.StatusInternalServerError
	w.site.mu.Unlock()
	p, err := w.coll.FetchAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Failed != p.Total {
		t.Errorf("progress: %+v", p)
	}
	if after := w.list(model.JobFilter{HideClosed: true}).Total; after != before {
		t.Errorf("failed fetches changed open jobs: %d -> %d", before, after)
	}
}
