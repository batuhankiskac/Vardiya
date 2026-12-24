package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var ctx = context.Background()

// fixedNow is the "current time" of every engine under test.
var fixedNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// scripted is an llm.Provider whose answers are keyed by Request.SchemaName.
// A handler gets the 1-based call number for its schema and the request.
type scripted struct {
	mu       sync.Mutex
	n        map[string]int
	total    int
	handlers map[string]func(n int, r llm.Request) (string, error)
}

func newScripted() *scripted {
	s := &scripted{n: map[string]int{}, handlers: map[string]func(int, llm.Request) (string, error){}}
	s.handlers["job_extraction"] = extractAnswer
	s.handlers["job_match"] = matchAnswer
	s.handlers["cv_selection"] = func(int, llm.Request) (string, error) {
		return `{"fact_ids":["exp.atolye.b1","proj.webserv.b1"],"skills":["skill.go"],"rationale_tr":"Go ve REST vurgulandı."}`, nil
	}
	s.handlers["cv_bullets"] = func(int, llm.Request) (string, error) {
		return `{"bullets":[{"fact_id":"exp.atolye.b1","text":"Added pagination and filtering endpoints to a Go REST service."},{"fact_id":"proj.webserv.b1","text":"Wrote an epoll based HTTP/1.1 server with CGI support in C++98."}]}`, nil
	}
	s.handlers["entailment"] = func(int, llm.Request) (string, error) {
		return `{"results":[{"id":"exp.atolye.b1","verdict":"supported","reason":"kaynakta var"},{"id":"proj.webserv.b1","verdict":"supported","reason":"kaynakta var"}]}`, nil
	}
	s.handlers["cover_letter"] = func(int, llm.Request) (string, error) {
		letter := "Dear Hiring Team,\\n\\nI am applying for the role. " +
			strings.Repeat("At Atölye Yazılım I extended a Go REST service with pagination and filtering endpoints. ", 3) +
			"\\n\\nBest regards,\\nAyşe Örnek"
		return `{"text":"` + letter + `","fact_ids":["exp.atolye.b1"]}`, nil
	}
	s.handlers["form_answers"] = func(int, llm.Request) (string, error) {
		return `{"answers":[{"key":"why_company","text":"","fact_ids":[]},{"key":"why_role","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]},{"key":"relevant_experience","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]}]}`, nil
	}
	return s
}

func (s *scripted) ID() string         { return "fake" }
func (s *scripted) Kind() llm.Kind     { return llm.KindOpenAI }
func (s *scripted) NativeSchema() bool { return true }
func (s *scripted) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (s *scripted) Complete(_ context.Context, r llm.Request) (llm.Response, error) {
	s.mu.Lock()
	s.n[r.SchemaName]++
	s.total++
	n := s.n[r.SchemaName]
	h := s.handlers[r.SchemaName]
	s.mu.Unlock()
	if h == nil {
		return llm.Response{}, llm.Permanent(fmt.Errorf("no scripted answer for %q", r.SchemaName))
	}
	txt, err := h(n, r)
	return llm.Response{Text: txt, Provider: "fake", Model: "fake-1"}, err
}

func (s *scripted) calls(schema string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n[schema]
}

func (s *scripted) set(schema string, h func(n int, r llm.Request) (string, error)) {
	s.mu.Lock()
	s.handlers[schema] = h
	s.mu.Unlock()
}

// extractAnswer answers the extraction schema from the posting text itself:
// a deadline (with a verbatim quote) when the text contains 31.12.2026.
func extractAnswer(_ int, r llm.Request) (string, error) {
	low := strings.ToLower(r.User)
	et := "unknown"
	if strings.Contains(low, "intern") || strings.Contains(low, "staj") {
		et = "internship"
	}
	deadline, ev := "null", "[]"
	if strings.Contains(r.User, "31.12.2026") {
		deadline = `"2026-12-31"`
		ev = `[{"field":"deadline","quote":"31.12.2026"}]`
	}
	return fmt.Sprintf(`{"employment_type":"%s","remote":"unknown","city":null,"country":null,"deadline":%s,
	"language":"en","role_category":"software","seniority":"unknown","skills_required":["Go","SQL"],"skills_nice":[],
	"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},
	"summary_tr":"Yazılım rolü.","salary_text":null,"evidence":%s}`, et, deadline, ev), nil
}

// matchAnswer cites skill.go when the profile text in the prompt has it.
func matchAnswer(_ int, r llm.Request) (string, error) {
	cite, status := `"skill.go"`, "met"
	if !strings.Contains(r.User, "[skill.go]") {
		cite, status = "", "unknown"
	}
	return fmt.Sprintf(`{"requirements":[
	 {"text":"Go","weight":"must","weight_source":"stated","status":"%s","fact_ids":[%s],"note":"Go biliyor"},
	 {"text":"Kubernetes","weight":"nice","weight_source":"stated","status":"not_met","fact_ids":[],"note":"yok"}],
	 "verdict_tr":"Uygun görünüyor.","gaps":["Kubernetes"]}`, status, cite), nil
}

// world is the whole app minus the UI.
type world struct {
	t        *testing.T
	dir      string
	st       *store.Store
	srv      *httptest.Server
	site     *fakeSite
	keys     *llm.MemoryKeys
	llm      *llm.Manager
	prov     *scripted
	coll     *collect.Collector
	pipe     *pipeline.Pipeline
	match    *match.Engine
	apply    *apply.Engine
	profile  *profile.Profile
	clockMu  sync.Mutex
	clock    time.Time
	profPath string
}

// fakeSite serves ATS, aggregator and Kariyer.net fixtures with switchable content.
type fakeSite struct {
	mu       sync.Mutex
	lever    []byte
	remotive []byte
	hits     map[string]int
	fail     map[string]int // path prefix -> status code to return
}

func testdata(t testing.TB, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "sources", "testdata", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newSite(t testing.TB) *fakeSite {
	return &fakeSite{
		lever: testdata(t, "lever_dreamgames.json"), hits: map[string]int{}, fail: map[string]int{},
		remotive: []byte(`{"jobs":[]}`),
	}
}

func (f *fakeSite) set(field *[]byte, b string) {
	f.mu.Lock()
	*field = []byte(b)
	f.mu.Unlock()
}

func (f *fakeSite) handler(t testing.TB) http.Handler {
	rollic := testdata(t, "greenhouse_rollic.json")
	kSearch := testdata(t, "kariyer_search.json")
	kDetail := testdata(t, "kariyer_detail.json")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		for p, code := range f.fail {
			if strings.HasPrefix(r.URL.Path, p) {
				f.mu.Unlock()
				http.Error(w, "boom", code)
				return
			}
		}
		lever, rem := f.lever, f.remotive
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/boards/rollic/jobs":
			w.Write(rollic)
		case r.URL.Path == "/v0/postings/dreamgames":
			w.Write(lever)
		case r.URL.Path == "/api/remote-jobs":
			w.Write(rem)
		case r.URL.Path == "/search":
			w.Write(kSearch)
		case r.URL.Path == "/job":
			w.Write(kDetail)
		default:
			http.NotFound(w, r)
		}
	})
}

func companies() []model.Company {
	return []model.Company{
		{Slug: "rollic", Name: "Rollic", ATS: model.ATSGreenhouse, Board: "rollic"},
		{Slug: "dream-games", Name: "Dream Games", ATS: model.ATSLever, Board: "dreamgames"},
		{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "feed"},
		{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer, Board: "feed", Keywords: []string{"staj", "stajyer", "uzman"}},
	}
}

// newWorld wires everything over a temp data dir. Providers: one scripted
// fake, routed for both classes.
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, dir: t.TempDir(), site: newSite(t), keys: &llm.MemoryKeys{}, prov: newScripted(), clock: fixedNow}
	st, err := store.Open(filepath.Join(w.dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	w.st = st
	t.Cleanup(func() { w.st.Close() })
	w.srv = httptest.NewServer(w.site.handler(t))
	t.Cleanup(w.srv.Close)
	if err := st.SyncCompanies(ctx, companies()); err != nil {
		t.Fatal(err)
	}

	reg := sources.Registry{}
	for _, s := range []sources.Source{
		&sources.Greenhouse{BaseURL: w.srv.URL},
		&sources.Lever{BaseURL: w.srv.URL, EUBaseURL: w.srv.URL},
		&sources.Remotive{BaseURL: w.srv.URL},
		&sources.Kariyer{BaseURL: w.srv.URL, SiteURL: "https://www.kariyer.net", PageSize: 25, DetailLimit: 5},
	} {
		reg[s.ATS()] = s
	}
	w.coll = collect.New(st, reg, collect.Options{Workers: 3, Client: http.DefaultClient, Now: w.now})

	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m", MaxConcurrency: 4}); err != nil {
		t.Fatal(err)
	}
	w.keys.Set("fake", "sk-test-SECRET-KEY-123")
	w.llm = llm.NewManager(llm.NewDeps(st), w.keys)
	w.llm.Sleep = func(context.Context, time.Duration) error { return nil }
	w.llm.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return w.prov, nil }
	for _, c := range []string{llm.ClassBulk, llm.ClassQuality} {
		if err := w.llm.SetRoute(ctx, c, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	w.pipe = pipeline.New(st, w.llm)
	w.pipe.RetryDelay = time.Millisecond
	w.pipe.Workers = 3
	w.pipe.Now = w.now

	p, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	w.profile = p
	w.profPath = filepath.Join(w.dir, profile.FileName)
	profText, _ := profile.Marshal(p)
	if err := os.WriteFile(w.profPath, []byte(profText), 0o644); err != nil {
		t.Fatal(err)
	}
	prof := func() (*profile.Profile, error) { return w.profile, nil }
	w.match = match.NewEngine(st, w.llm, prof)
	w.match.Now = w.now
	w.match.Workers = 3
	w.apply = &apply.Engine{Store: st, Profile: prof, LLM: w.llm, DataDir: w.dir, Now: w.now}
	return w
}

func (w *world) now() time.Time {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	w.clock = w.clock.Add(time.Second)
	return w.clock
}

func (w *world) fetchAll() model.FetchProgress {
	w.t.Helper()
	p, err := w.coll.FetchAll(ctx)
	if err != nil {
		w.t.Fatalf("FetchAll: %v", err)
	}
	return p
}

func (w *world) list(f model.JobFilter) model.JobList {
	w.t.Helper()
	l, err := w.st.ListJobs(ctx, f, model.Page{Limit: 200})
	if err != nil {
		w.t.Fatal(err)
	}
	return l
}

func (w *world) jobByTitle(title string) model.Job {
	w.t.Helper()
	for _, it := range w.list(model.JobFilter{States: nil}).Items {
		if it.Title == title {
			j, err := w.st.GetJob(ctx, it.ID)
			if err != nil {
				w.t.Fatal(err)
			}
			return j
		}
	}
	w.t.Fatalf("no job titled %q", title)
	return model.Job{}
}

// runQueue starts the pipeline workers and waits until the queue is drained.
func (w *world) runQueue() {
	w.t.Helper()
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := w.pipe.Start(cctx); err != nil {
		w.t.Fatal(err)
	}
	waitFor(w.t, "queue drained", func() bool {
		p, r, _, _, err := w.st.QueueCounts(ctx, store.KindExtract)
		return err == nil && p+r == 0
	})
}

// waitFor waits for cond. The deadline only ends a hang, so it is far above
// what a busy machine needs.
func waitFor(t testing.TB, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func mustJSON(t testing.TB, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
