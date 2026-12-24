package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r15Prov answers every schema and counts the answers it gave per prompt.
type r15Prov struct {
	mu    sync.Mutex
	paid  map[string]int // schema + prompt -> answers returned
	n     map[string]int
	delay func() time.Duration
	hook  func(ctx context.Context, r llm.Request) // runs while the call is in flight
}

func (p *r15Prov) ID() string         { return "fake" }
func (p *r15Prov) Kind() llm.Kind     { return llm.KindOpenAI }
func (p *r15Prov) NativeSchema() bool { return true }
func (p *r15Prov) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (p *r15Prov) Complete(ctx context.Context, r llm.Request) (llm.Response, error) {
	p.mu.Lock()
	hook, delay := p.hook, p.delay
	p.mu.Unlock()
	if delay != nil {
		select {
		case <-time.After(delay()):
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		}
	}
	if hook != nil {
		hook(ctx, r)
	}
	p.mu.Lock()
	p.paid[r.SchemaName+"\x00"+r.User]++
	p.n[r.SchemaName]++
	p.mu.Unlock()
	return llm.Response{Text: r15Answer(r), Provider: "fake", Model: "m"}, nil
}
func (p *r15Prov) set(h func(context.Context, llm.Request)) { p.mu.Lock(); p.hook = h; p.mu.Unlock() }
func (p *r15Prov) count(s string) int                       { p.mu.Lock(); defer p.mu.Unlock(); return p.n[s] }

func r15Answer(r llm.Request) string {
	switch r.SchemaName {
	case "job_extraction":
		sum := "Backend role."
		if strings.Contains(r.User, "Payroll") {
			sum = "Payroll role."
		}
		return `{"employment_type":"internship","remote":"unknown","city":null,"country":null,"deadline":null,"language":"en","role_category":"software","seniority":"unknown","skills_required":["Go","SQL"],"skills_nice":[],"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},"summary_tr":"` + sum + `","salary_text":null,"evidence":[]}`
	case "job_match":
		return `{"requirements":[{"text":"Go","weight":"must","weight_source":"stated","status":"met","fact_ids":["skill.go"],"note":"ok"}],"verdict_tr":"Uygun.","gaps":[]}`
	case "cv_selection":
		return `{"fact_ids":["exp.atolye.b1","proj.webserv.b1"],"skills":["skill.go"],"rationale_tr":"Go."}`
	case "cv_bullets":
		return `{"bullets":[{"fact_id":"exp.atolye.b1","text":"Added pagination and filtering endpoints to a Go REST service."},{"fact_id":"proj.webserv.b1","text":"Wrote an epoll based HTTP/1.1 server with CGI support in C++98."}]}`
	case "entailment":
		return `{"results":[{"id":"exp.atolye.b1","verdict":"supported","reason":"x"},{"id":"proj.webserv.b1","verdict":"supported","reason":"x"}]}`
	case "cover_letter":
		return `{"text":"Dear Hiring Team,\n\n` + strings.Repeat("At Atölye Yazılım I extended a Go REST service with pagination and filtering endpoints. ", 4) + `\n\nBest regards","fact_ids":["exp.atolye.b1"]}`
	case "form_answers":
		return `{"answers":[{"key":"why_company","text":"","fact_ids":[]},{"key":"why_role","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]},{"key":"relevant_experience","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]}]}`
	case "learning_plan":
		return `{"summary_tr":"Özet","weeks":[{"goal_tr":"a","tasks_tr":["b","b2","b3"],"resources":[]},{"goal_tr":"c","tasks_tr":["d","d2","d3"],"resources":[]}],"project":{"title_tr":"p","description_tr":"d","deliverables_tr":["x"],"fact_hint_tr":""}}`
	}
	return `{}`
}

type r15Board struct {
	mu    sync.Mutex
	jobs  map[string][][2]string // board -> {id, title}
	delay time.Duration
	gate  chan struct{} // closed or nil: answer at once
	hit   chan string
}

func (b *r15Board) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Path)
	b.mu.Lock()
	gate, d := b.gate, b.delay
	b.mu.Unlock()
	select {
	case b.hit <- name:
	default:
	}
	if gate != nil {
		<-gate
	}
	time.Sleep(d)
	b.mu.Lock()
	out := []map[string]any{}
	for _, j := range b.jobs[name] {
		out = append(out, map[string]any{"id": j[0], "text": j[1], "hostedUrl": "https://jobs.example.com/" + name + "/" + j[0],
			"description": "<p>We need " + j[1] + ". You write Go services with SQL and REST in a small team.</p>", "categories": map[string]any{"location": "Istanbul, Turkey"}})
	}
	b.mu.Unlock()
	_ = json.NewEncoder(w).Encode(out)
}

type r15World struct {
	dir                       string
	st                        *store.Store
	prov                      *r15Prov
	keys                      *llm.MemoryKeys
	coll                      *collect.Collector
	pipe                      *pipeline.Pipeline
	eng                       *match.Engine
	ap                        *autopilot.Runner
	file                      profile.File
	src                       *SourceService
	pipeSvc                   *PipelineService
	matchSvc                  *MatchService
	apSvc                     *AutopilotService
	jobs                      *JobService
	qual                      *QualityService
	saved                     *SavedSearchService
	data                      *DataService
	set                       *SettingsService
	prof                      *ProfileService
	apply                     *ApplyService
	ins                       *InsightsService
	trk                       *TrackerService
	mu                        sync.Mutex
	lastPipe                  model.PipelineProgress
	ctx                       context.Context
	cancel                    context.CancelFunc
	extractEvents, matchEvent atomic.Int64
}

func r15Profile(t testing.TB) *profile.Profile {
	p, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	p.Preferences = profile.Preferences{}
	return p
}

// r15Open wires the services over dir the way main.go does.
func r15Open(t testing.TB, dir string, srv *httptest.Server, prov *r15Prov, companies int) *r15World {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	w := &r15World{dir: dir, st: st, prov: prov, keys: &llm.MemoryKeys{}}
	bg := context.Background()
	var cos []model.Company
	for i := range companies {
		cos = append(cos, model.Company{Slug: fmt.Sprintf("co%d", i), Name: fmt.Sprintf("Örnek %d", i), ATS: model.ATSLever, Board: fmt.Sprintf("co%d", i)})
	}
	if err := st.SyncCompanies(bg, cos); err != nil {
		t.Fatal(err)
	}
	w.coll = collect.New(st, sources.Registry{model.ATSLever: &sources.Lever{BaseURL: srv.URL}}, collect.Options{Workers: 4, Client: srv.Client()})
	_ = w.keys.Set("fake", "k")
	m := llm.NewManager(llm.NewDeps(st), w.keys)
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if _, err := st.Provider(bg, "fake"); err != nil {
		_ = st.SaveProvider(bg, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", BaseURL: "https://example.com", Model: "m", MaxConcurrency: 4})
		_ = m.SetRoute(bg, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"})
		_ = m.SetRoute(bg, llm.ClassQuality, llm.Route{ProviderID: "fake", Model: "m"})
	}
	w.file = profile.File{Path: filepath.Join(dir, profile.FileName)}
	if !w.file.Exists() {
		if _, err := w.file.Save(r15Profile(t)); err != nil {
			t.Fatal(err)
		}
	}
	w.pipe = pipeline.New(st, m)
	w.pipe.RetryDelay = time.Millisecond
	w.pipe.Emit = func(p model.PipelineProgress) {
		w.mu.Lock()
		w.lastPipe = p
		w.mu.Unlock()
	}
	w.pipeSvc = NewPipelineService(w.pipe, nil)
	w.eng = match.NewEngine(st, m, w.file.Load)
	w.matchSvc = NewMatchService(w.eng, st, w.file)
	ae := &apply.Engine{Store: st, Profile: w.file.Load, LLM: m, DataDir: dir, Variant: w.file.ActiveName}
	w.apply = NewApplyService(ae, st, w.file)
	w.ins = NewInsightsService(&insights.Engine{Store: st, Profile: w.file.Load, LLM: m}, &interview.Engine{Store: st, Profile: w.file.Load, LLM: m}, st)
	w.src = NewSourceService(st, w.coll, nil)
	w.src.Profile = w.file.Load
	w.jobs = NewJobService(st)
	w.jobs.Profile = w.file.Load
	w.ap = autopilot.New(st, w.file.Load, w.pipe, w.eng)
	w.ap.Busy = func() string {
		if w.coll.Progress().Running || w.eng.Active() {
			return "busy"
		}
		return ""
	}
	w.apSvc = NewAutopilotService(w.ap, st)
	w.src.AfterRun = func(since string) {
		if w.apSvc.Enabled(bg) {
			w.apSvc.Kick("fetch")
		} else {
			w.pipeSvc.ExtractNewSince(bg, since)
		}
		_, _ = qualityscan.Run(bg, st, time.Now())
	}
	w.qual, w.saved, w.data = NewQualityService(st), NewSavedSearchService(st), NewDataService(st, dir, "t")
	w.set, w.prof, w.trk = NewSettingsService(st, m), NewProfileService(w.file, st, m), NewTrackerService(st)
	w.ctx, w.cancel = context.WithCancel(bg)
	return w
}

// start runs the startup hooks that own background work.
func (w *r15World) start(t testing.TB) {
	w.src.mu.Lock()
	w.src.ctx = w.ctx
	w.src.mu.Unlock()
	for _, f := range []func(context.Context, application.ServiceOptions) error{w.pipeSvc.ServiceStartup, w.prof.ServiceStartup, w.matchSvc.ServiceStartup, w.apSvc.ServiceStartup} {
		if err := f(w.ctx, application.ServiceOptions{}); err != nil {
			t.Fatal(err)
		}
	}
}

func r15Setup(t testing.TB, companies, perBoard int) (*r15World, *r15Board, *httptest.Server) {
	b := &r15Board{jobs: map[string][][2]string{}, hit: make(chan string, 100)}
	for c := range companies {
		name := fmt.Sprintf("co%d", c)
		for i := range perBoard {
			b.jobs[name] = append(b.jobs[name], [2]string{fmt.Sprintf("%d-%d", c, i), fmt.Sprintf("Go Developer Intern %c%d", 'A'+c, i)})
		}
	}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	prov := &r15Prov{paid: map[string]int{}, n: map[string]int{}}
	w := r15Open(t, t.TempDir(), srv, prov, companies)
	t.Cleanup(func() { w.cancel(); w.st.Close() })
	return w, b, srv
}

func r15Wait(t testing.TB, d time.Duration, what string, f func() bool) bool {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if f() {
			return true
		}
	}
	t.Errorf("timed out: %s", what)
	return false
}

// The board renames a posting while its old text is at the provider.
func TestBughuntR15BRetitleDuringExtraction(t *testing.T) {
	w, b, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	w.prov.set(func(context.Context, llm.Request) {
		once.Do(func() {
			b.mu.Lock()
			b.jobs["co0"][0][1] = "Payroll Specialist"
			b.mu.Unlock()
			if _, err := w.coll.FetchAll(bg); err != nil {
				t.Error(err)
			}
		})
	})
	w.start(t)
	if n, err := w.pipeSvc.ExtractJobs(bg, []int64{1}, false); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	r15Wait(t, 5*time.Second, "extraction", func() bool { p := w.pipeSvc.Progress(bg); return p.Total > 0 && !p.Active })
	j, _ := w.jobs.GetJob(bg, 1)
	if j.Title != "Payroll Specialist" {
		t.Fatalf("setup: %q", j.Title)
	}
	if j.ExtractionStatus == model.ExtractionDone && j.Summary != "Payroll role." {
		t.Errorf("%q is marked analysed with the summary and skills of the old posting: %q %v", j.Title, j.Summary, j.SkillsRequired)
	}
}

func TestBughuntR15BRetitleDuringScoring(t *testing.T) {
	w, b, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	w.prov.set(func(context.Context, llm.Request) {
		b.mu.Lock()
		b.jobs["co0"][0][1] = "Payroll Specialist"
		b.mu.Unlock()
		if _, err := w.coll.FetchAll(bg); err != nil {
			t.Error(err)
		}
	})
	if err := w.matchSvc.Start(bg, []int64{1}, true, false); err != nil {
		t.Fatal(err)
	}
	r15Wait(t, 5*time.Second, "match", func() bool { return !w.eng.Active() })
	j, _ := w.jobs.GetJob(bg, 1)
	if j.Title != "Payroll Specialist" {
		t.Fatalf("setup: %q", j.Title)
	}
	if j.MatchStatus == model.MatchRanked && !j.MatchStale {
		t.Errorf("%q shows the score of the old posting (%v) as current", j.Title, j.MatchScore)
	}
}

// Two boxes ticked quickly while something else holds the one database connection.
func TestBughuntR15BPlanTicks(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	p, err := w.ins.GeneratePlan(bg, "Kubernetes", 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ins.SavePlan(bg, p.SkillKey, true); err != nil {
		t.Fatal(err)
	}
	lost := 0
	const rounds = 40
	for range rounds {
		ids := []string{p.Weeks[0].Tasks[0].ID, p.Weeks[0].Tasks[1].ID}
		for _, id := range ids {
			_, _ = w.ins.SetPlanTask(bg, p.SkillKey, id, false)
		}
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := w.ins.SetPlanTask(bg, p.SkillKey, id, true); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if got, _ := w.ins.Plan(bg, p.SkillKey); len(got.Done) != 2 {
			lost++
		}
	}
	if lost > 0 {
		t.Errorf("a tick was lost in %d of %d rounds", lost, rounds)
	}
}

// The user removes an own company while its board is being fetched.
func TestBughuntR15BRemovedCompanyStillAdds(t *testing.T) {
	w, b, _ := r15Setup(t, 0, 0)
	bg := context.Background()
	slug, err := w.src.AddCompany(bg, "Örnek Yazılım", model.ATSLever, "ornek", "")
	if err != nil {
		t.Fatal(err)
	}
	b.jobs["ornek"] = [][2]string{{"1", "Go Developer"}}
	b.gate = make(chan struct{})
	if err := w.src.FetchCompany(slug); err != nil {
		t.Fatal(err)
	}
	<-b.hit
	if err := w.src.RemoveCompany(bg, slug); err != nil {
		t.Fatal(err)
	}
	close(b.gate)
	time.Sleep(50 * time.Millisecond)
	r15Wait(t, 5*time.Second, "fetch", func() bool { return !w.coll.Progress().Running })
	if l, _ := w.jobs.ListJobs(bg, model.JobFilter{HideClosed: true}, model.Page{}); l.Total != 0 {
		t.Errorf("%d postings of the removed company arrived afterwards; no source will ever close them", l.Total)
	}
}

// Removed or switched off while it waits in the queue of "fetch all".
func TestBughuntR15BSourceOffWhileQueued(t *testing.T) {
	w, b, _ := r15Setup(t, 8, 1)
	bg := context.Background()
	slug, err := w.src.AddCompany(bg, "Zz Örnek", model.ATSLever, "zz", "")
	if err != nil {
		t.Fatal(err)
	}
	b.jobs["zz"] = [][2]string{{"1", "Go Developer"}}
	b.gate = make(chan struct{})
	if err := w.src.FetchAll(); err != nil {
		t.Fatal(err)
	}
	<-b.hit
	if err := w.src.RemoveCompany(bg, slug); err != nil {
		t.Fatal(err)
	}
	if err := w.src.SetSourceEnabled(bg, "co7", false); err != nil {
		t.Fatal(err)
	}
	close(b.gate)
	r15Wait(t, 5*time.Second, "fetch", func() bool { p := w.coll.Progress(); return !p.Running && p.Total > 0 })
	l, _ := w.jobs.ListJobs(bg, model.JobFilter{}, model.Page{Limit: 100})
	for _, j := range l.Items {
		if j.CompanySlug == slug {
			t.Errorf("removed company fetched: %s", j.Title)
		}
		if j.CompanySlug == "co7" {
			t.Errorf("switched off source fetched: %s", j.Title)
		}
	}
}

// The user merges a copy away while its package is being written.
func TestBughuntR15BMergeDuringPackage(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 2)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	w.prov.set(func(context.Context, llm.Request) {
		once.Do(func() {
			if err := w.qual.Merge(bg, 1, 2); err != nil {
				t.Error(err)
			}
		})
	})
	if _, err := w.apply.Generate(bg, 1, "en", ""); err != nil {
		t.Logf("generate: %v", err)
		return
	}
	tracked, _ := w.trk.ListTracked(bg)
	kept, _ := w.apply.Get(bg, 2)
	if len(tracked) == 0 && kept == nil {
		j, _ := w.jobs.GetJob(bg, 1)
		t.Errorf("the package belongs to the hidden copy (state %s); the job in the inbox has none and the tracker is empty", j.UserState)
	}
}

// The profile is switched just after a run has read it.
func TestBughuntR15BSwitchVariantAtMatchStart(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := w.prof.CreateVariant(bg, "other"); err != nil {
		t.Fatal(err)
	}
	p, _ := w.file.Load()
	p.Skills = p.Skills[:1]
	if r := w.prof.Save(bg, *p); !r.OK {
		t.Fatal(r.Error, r.Issues)
	}
	if _, err := w.prof.SetActiveVariant(bg, "main"); err != nil {
		t.Fatal(err)
	}
	w.eng.Profile = func() (*profile.Profile, error) {
		p, err := w.file.Load()
		if _, serr := w.prof.SetActiveVariant(bg, "other"); serr != nil {
			t.Error(serr)
		}
		return p, err
	}
	if _, err := w.eng.RunExclusive(bg, match.RunRequest{IDs: []int64{1}, Selected: true}); err != nil {
		t.Fatal(err)
	}
	j, _ := w.jobs.GetJob(bg, 1)
	if j.MatchStatus == model.MatchRanked && !j.MatchStale {
		t.Error("the score made with the main profile is shown as current for the other profile")
	}
}

// The answer is there when the app is closed: the next start pays again.
func TestBughuntR15BAnswerAtQuitIsPaidTwice(t *testing.T) {
	w, _, srv := r15Setup(t, 1, 1)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	w.prov.set(func(context.Context, llm.Request) { w.cancel() })
	w.start(t)
	if _, err := w.pipeSvc.ExtractJobs(bg, []int64{1}, false); err != nil {
		t.Fatal(err)
	}
	r15Wait(t, 5*time.Second, "call", func() bool { return w.prov.count("job_extraction") == 1 })
	time.Sleep(100 * time.Millisecond)
	w.st.Close()
	w.prov.set(nil)
	w2 := r15Open(t, w.dir, srv, w.prov, 1)
	defer func() { w2.cancel(); time.Sleep(20 * time.Millisecond); w2.st.Close() }()
	w2.start(t)
	r15Wait(t, 5*time.Second, "resume", func() bool { j, _ := w2.jobs.GetJob(bg, 1); return j.ExtractionStatus == model.ExtractionDone })
	if n := w.prov.count("job_extraction"); n != 1 {
		t.Errorf("the same posting was answered (and charged) %d times", n)
	}
}

// The hourly mail check decides on states it read before; the user changes one meanwhile.
func TestBughuntR15BMailCheckOverwritesUser(t *testing.T) {
	svc, st, keys := newEmailService(t)
	bg := context.Background()
	id := serviceJob(t, st, "acme", "Acme", "Backend Intern", model.StateApplied)
	if err := svc.SaveIMAP(bg, emailimport.IMAPConfig{Host: "imap.example.com", Port: 993, Username: "u@example.com", Folder: "INBOX", Security: emailimport.SecurityTLS, Senders: []string{"x@example.com"}}, "pw", false); err != nil {
		t.Fatal(err)
	}
	_ = keys
	var msgs [][]byte
	for i := range 200 {
		msgs = append(msgs, []byte(fmt.Sprintf("From: HR <hr@other%d.example>\r\nSubject: Thank you for applying to Other%d\r\nMessage-ID: <m%d@x>\r\nDate: Mon, 21 Dec 2026 10:00:00 +0000\r\n\r\nWe have received your application. Thank you for applying.\r\n", i, i, i)))
	}
	msgs = append(msgs, []byte("From: Acme HR <hr@acme.com>\r\nSubject: Interview invitation - Acme\r\nMessage-ID: <last@x>\r\nDate: Mon, 28 Dec 2026 10:00:00 +0000\r\n\r\nWe would like to invite you to an interview for the Backend Intern position at Acme.\r\n"))
	svc.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: msgs}, nil
	}
	done := make(chan error, 1)
	go func() { _, err := svc.CheckResponses(bg); done <- err }()
	r15Wait(t, 5*time.Second, "scan", func() bool { l, _ := svc.ResponseLog(bg, 5); return len(l) > 0 })
	if err := st.SetUserState(bg, id, model.StateOffer); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	h, _ := st.StateHistory(bg, id)
	j, _ := st.GetJob(bg, id)
	if j.UserState != model.StateOffer {
		t.Errorf("the user marked an offer, the mail check set it back to %s (history %+v)", j.UserState, h)
	}
}

// ---- double calls ----

func TestBughuntR15BDoubleReset(t *testing.T) {
	w, _, _ := r15Setup(t, 2, 40)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	broken, failed := 0, 0
	const rounds = 5
	for range rounds {
		var wg sync.WaitGroup
		paths := make([]string, 2)
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := w.data.ResetDB(bg)
				paths[i], errs[i] = r.PreBackup, err
			}()
		}
		wg.Wait()
		for i := range 2 {
			if errs[i] != nil {
				failed++
			} else if _, err := backup.StageImport(paths[i], t.TempDir()); err != nil {
				broken++
				t.Logf("%s: %v", paths[i], err)
			}
		}
	}
	if broken > 0 || failed > 0 {
		t.Errorf("%d rounds: %d broken safety backups reported as good, %d calls failed", rounds, broken, failed)
	}
}

func TestBughuntR15BDoubleImport(t *testing.T) {
	w, _, _ := r15Setup(t, 2, 40)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		d := filepath.Join(w.dir, "applications", fmt.Sprint("a", i))
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "x.txt"), []byte("x"), 0o644)
	}
	zip := filepath.Join(t.TempDir(), "b.zip")
	if _, err := backup.Export(bg, w.st.DB(), w.dir, "t", zip); err != nil {
		t.Fatal(err)
	}
	none, partial := 0, 0
	var errsN atomic.Int32
	for range 10 {
		dst := t.TempDir()
		var wg sync.WaitGroup
		var ok atomic.Int32
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := backup.StageImport(zip, dst); err == nil {
					ok.Add(1)
				} else {
					errsN.Add(1)
				}
			}()
		}
		wg.Wait()
		if !backup.HasPending(dst) {
			none++
		} else if m, _ := filepath.Glob(filepath.Join(dst, "pending", "applications", "*", "x.txt")); len(m) != 40 {
			partial++
		}
	}
	if none+partial > 0 {
		t.Errorf("10 rounds: nothing staged %d, partly staged %d, errors %d", none, partial, errsN.Load())
	}
}

func TestBughuntR15BDoubleGenerate(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	w.prov.delay = func() time.Duration { return 10 * time.Millisecond }
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := w.apply.Generate(bg, 1, "en", "")
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	t.Logf("cover letters paid: %d", w.prov.count("cover_letter"))
}

func TestBughuntR15BDoubleProfile(t *testing.T) {
	w, _, _ := r15Setup(t, 1, 1)
	bg := context.Background()
	bad := 0
	for i := range 60 {
		p, err := w.file.Load()
		if err != nil {
			t.Fatal(err)
		}
		a := profile.Labels(p)[0]
		c := *p
		c.Basics.City = fmt.Sprintf("City%d", i)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); w.prof.Save(bg, c) }()
		go func() {
			defer wg.Done()
			_, _ = w.prof.ApplyLabels(bg, "en", []profile.LabelEdit{{Key: a.Key, Text: fmt.Sprint("L", i)}})
		}()
		wg.Wait()
		if q, _ := w.file.Load(); q.Basics.City != c.Basics.City {
			bad++
		}
	}
	t.Logf("saved form lost to a concurrent label save: %d of 60", bad)
}

// ---- everything at once ----

func (w *r15World) quiet() bool {
	if w.ap.Running() { // before the queue is read: it may still add to it
		return false
	}
	pend, run, _, _, err := w.st.QueueCounts(context.Background(), "")
	return err == nil && pend+run == 0 && !w.eng.Active() && !w.coll.Progress().Running && !w.ap.Running()
}

// settle waits until nothing has run for a while. One quiet moment is not the
// end: when a fetch run is over, AfterRun still starts the autopilot, which
// queues new work. A stuck item is never quiet and runs into the timeout.
func (w *r15World) settle(t testing.TB, d time.Duration, what string) bool {
	t.Helper()
	busy := time.Now()
	return r15Wait(t, d, what, func() bool {
		if !w.quiet() {
			busy = time.Now()
		}
		return time.Since(busy) > 250*time.Millisecond
	})
}

func (w *r15World) invariants(t testing.TB, seed int64) {
	bg := context.Background()
	q := func(s string, a ...any) (n int) {
		if err := w.st.DB().QueryRow(s, a...).Scan(&n); err != nil {
			t.Errorf("seed %d: %s: %v", seed, s, err)
		}
		return
	}
	if n := q(`SELECT COUNT(*) FROM jobs WHERE extraction_status='queued' AND 'extract:'||id NOT IN (SELECT key FROM job_queue WHERE state IN ('pending','running'))`); n > 0 {
		t.Errorf("seed %d: %d jobs say 'queued' but nothing is in the queue", seed, n)
	}
	if n := q(`SELECT COUNT(*) FROM job_queue WHERE state='running'`); n > 0 {
		t.Errorf("seed %d: %d items stuck running", seed, n)
	}
	if n := q(`SELECT COUNT(*) FROM job_merges WHERE into_id IN (SELECT job_id FROM job_merges)`); n > 0 {
		t.Errorf("seed %d: merge chain", seed)
	}
	l, err := w.jobs.ListJobs(bg, model.JobFilter{States: []model.UserState{"new", "saved", "hidden", "preparing", "applied", "interview", "offer", "rejected"}}, model.Page{Limit: 500})
	if err != nil {
		t.Errorf("seed %d: %v", seed, err)
	}
	if want := q(`SELECT COUNT(*) FROM jobs WHERE id NOT IN (SELECT job_id FROM job_merges)`); l.Total != want {
		t.Errorf("seed %d: list total %d, recount %d", seed, l.Total, want)
	}
	for _, it := range l.Items {
		if q(`SELECT COUNT(*) FROM job_merges WHERE job_id=?`, it.ID) > 0 {
			t.Errorf("seed %d: merged job %d visible", seed, it.ID)
		}
	}
	if n := q(`SELECT COUNT(*) FROM jobs WHERE id NOT IN (SELECT rowid FROM jobs_fts)`); n > 0 {
		t.Errorf("seed %d: %d jobs not searchable", seed, n)
	}
	if n := q(`SELECT COUNT(*) FROM (SELECT job_id, to_state, LAG(to_state) OVER (PARTITION BY job_id ORDER BY id) p, from_state FROM job_state_history) WHERE p IS NOT NULL AND p<>from_state`); n > 0 {
		t.Errorf("seed %d: broken state history %d", seed, n)
	}
}

func TestBughuntR15BChaos(t *testing.T) {
	seeds := 12
	if v := os.Getenv("R15_SEEDS"); v != "" {
		fmt.Sscan(v, &seeds)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	base := runtime.NumGoroutine()
	stuck := 0
	for seed := int64(1); seed <= int64(seeds); seed++ {
		quit := seed%2 == 0
		rnd := rand.New(rand.NewSource(seed))
		w, b, srv := r15Setup(t, 5, 8)
		bg := context.Background()
		w.prov.delay = func() time.Duration { return time.Duration(rand.Intn(8)) * time.Millisecond }
		b.delay = 2 * time.Millisecond
		if _, err := w.apSvc.SaveSettings(bg, autopilot.Settings{Enabled: true, MaxExtractPerDay: 25, MaxRerankPerDay: 12, RerankTopK: 5}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.coll.FetchAll(bg); err != nil {
			t.Fatal(err)
		}
		w.start(t)
		stop := make(chan struct{})
		var wg sync.WaitGroup
		check := func(what string, err error) {
			if err == nil || errors.Is(err, ErrFetchRunning) || errors.Is(err, match.ErrBusy) || errors.Is(err, autopilot.ErrRunning) || errors.Is(err, store.ErrNotFound) {
				return
			}
			s := err.Error()
			if strings.Contains(s, "locked") || strings.Contains(s, "BUSY") || strings.Contains(s, "constraint") || strings.Contains(s, "no rows") || strings.Contains(s, "transaction") {
				t.Errorf("seed %d %s: %v", seed, what, err)
			}
		}
		notes := make([]string, 41)
		states := make([]model.UserState, 41)
		var opsN atomic.Int64
		var merging sync.Mutex // a merge undone during the export would look like a lost row
		actor := func(id int, f func(r *rand.Rand)) {
			r := rand.New(rand.NewSource(rnd.Int63()))
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
					}
					f(r)
					opsN.Add(1)
					time.Sleep(time.Duration(r.Intn(4)) * time.Millisecond)
				}
			}()
		}
		all := []model.UserState{"saved", "hidden", "applied", "interview", "new"}
		actor(0, func(r *rand.Rand) { check("fetch", w.src.FetchAll()) })
		actor(1, func(r *rand.Rand) { check("one", w.src.FetchCompany(fmt.Sprintf("co%d", r.Intn(5)))) })
		// Jobs 1-20 belong to one user actor each, so the last write is known.
		for k := range 2 {
			actor(2, func(r *rand.Rand) {
				id := 1 + k*10 + r.Intn(10)
				n := fmt.Sprint("note ", r.Int63())
				if err := w.trk.SaveTracking(bg, int64(id), model.TrackingUpdate{Notes: n}); err == nil {
					notes[id] = n
				} else {
					check("notes", err)
				}
				s := all[r.Intn(len(all))]
				if err := w.jobs.SetUserState(bg, int64(id), s); err == nil {
					states[id] = s
				} else {
					check("state", err)
				}
			})
		}
		actor(3, func(r *rand.Rand) {
			a, c := int64(21+r.Intn(20)), int64(21+r.Intn(20))
			merging.Lock()
			defer merging.Unlock()
			if r.Intn(2) == 0 {
				check("merge", w.qual.Merge(bg, a, c))
			} else {
				check("unmerge", w.qual.Unmerge(bg, a))
			}
		})
		actor(4, func(r *rand.Rand) {
			b.mu.Lock()
			n := fmt.Sprintf("co%d", r.Intn(5))
			i := r.Intn(len(b.jobs[n]))
			b.jobs[n][i][1] = fmt.Sprintf("Go Engineer Intern %s x%d", n, r.Intn(1e6))
			b.mu.Unlock()
			time.Sleep(10 * time.Millisecond)
		})
		actor(5, func(r *rand.Rand) {
			check("match", w.matchSvc.Start(bg, []int64{int64(1 + r.Intn(40)), int64(1 + r.Intn(40))}, r.Intn(2) == 0, r.Intn(3) == 0))
			_, err := w.pipeSvc.ExtractJobs(bg, []int64{int64(1 + r.Intn(40))}, r.Intn(3) == 0)
			check("extract", err)
			if r.Intn(10) == 0 {
				w.matchSvc.Cancel()
			}
		})
		actor(6, func(r *rand.Rand) {
			if _, err := w.ap.Run(w.ctx, "tick"); err != nil && w.ctx.Err() == nil {
				check("autopilot", err)
			}
		})
		actor(7, func(r *rand.Rand) {
			v, err := w.saved.Create(bg, fmt.Sprint("v", r.Int63()), model.JobFilter{Query: "go"})
			check("view", err)
			_, err = w.saved.List(bg)
			check("views", err)
			check("del", w.saved.Delete(bg, v.ID))
			merged := func() (n int) {
				_ = w.st.DB().QueryRow(`SELECT COUNT(*) FROM job_merges`).Scan(&n)
				return n
			}
			merging.Lock()
			hidden := merged() // merged copies are not in the CSV
			n, err := w.st.JobsCSV(bg, io.Discard)
			merging.Unlock()
			check("csv", err)
			if err == nil && n+hidden < 40 {
				t.Errorf("seed %d: csv %d rows, %d merged", seed, n, hidden)
			}
			if r.Intn(5) == 0 {
				_, err = backup.Export(bg, w.st.DB(), w.dir, "t", filepath.Join(w.dir, "x.zip"))
				check("backup", err)
				if err != nil {
					t.Errorf("seed %d backup: %v", seed, err)
				}
			}
		})
		actor(8, func(r *rand.Rand) {
			id := int64(1 + r.Intn(20))
			_, err := w.apply.Generate(bg, id, "en", "")
			check("generate", err)
			if r.Intn(2) == 0 {
				check("delpkg", w.apply.Delete(bg, id))
			}
			w.apSvc.Status(bg)
			_, _ = w.matchSvc.Status(bg)
			_, err = w.src.ListSources(bg)
			check("sources", err)
		})
		actor(9, func(r *rand.Rand) {
			p, err := w.file.Load()
			if err != nil {
				t.Errorf("seed %d: profile unreadable: %v", seed, err)
				return
			}
			p.Basics.Phone = fmt.Sprintf("+90 555 000 %04d", r.Intn(9999))
			if res := w.prof.Save(bg, *p); !res.OK {
				t.Errorf("seed %d: profile not saved: %s %v", seed, res.Error, res.Issues)
			}
			check("disable", w.src.SetSourceEnabled(bg, "co4", r.Intn(2) == 0))
		})
		time.Sleep(time.Duration(300+rnd.Intn(500)) * time.Millisecond)
		if quit { // quitting in the middle of all this
			w.cancel()
			w.eng.Cancel()
		}
		close(stop)
		wg.Wait()
		if quit {
			r15Wait(t, 20*time.Second, "stop", func() bool { return !w.eng.Active() && !w.coll.Progress().Running && !w.ap.Running() })
			time.Sleep(50 * time.Millisecond)
			w.st.Close()
			w2 := r15Open(t, w.dir, srv, w.prov, 5)
			w2.start(t)
			w = w2
			t.Cleanup(func() { w2.cancel(); w2.st.Close() })
		}
		if !w.settle(t, 30*time.Second, fmt.Sprintf("seed %d: idle", seed)) {
			p, r, d, f, _ := w.st.QueueCounts(bg, "")
			t.Logf("queue %d %d %d %d active=%v", p, r, d, f, w.eng.Active())
		}
		for id := 1; id <= 20; id++ {
			j, err := w.jobs.GetJob(bg, int64(id))
			if err != nil {
				t.Errorf("seed %d: %v", seed, err)
				continue
			}
			if notes[id] != "" && j.Notes != notes[id] {
				t.Errorf("seed %d: notes of %d lost: %q want %q", seed, id, j.Notes, notes[id])
			}
			if states[id] != "" && j.UserState != states[id] && j.UserState != model.StatePreparing {
				t.Errorf("seed %d: state of %d is %s, user set %s", seed, id, j.UserState, states[id])
			}
		}
		w.invariants(t, seed)
		w.mu.Lock()
		if w.lastPipe.Active {
			stuck++
			t.Logf("seed %d: last progress event still says running: %+v", seed, w.lastPipe)
		}
		w.mu.Unlock()
		used := w.apSvc.Status(bg)
		t.Logf("seed %d quit=%v ops=%d extract=%d match=%d ap=%+v/%+v waiting=%q", seed, quit, opsN.Load(), w.prov.count("job_extraction"), w.prov.count("job_match"), used.Extract, used.Rerank, used.Waiting)
		w.cancel()
		w.st.Close()
		srv.Close()
	}
	if stuck > 0 {
		t.Errorf("progress stuck on running in %d of %d runs", stuck, seeds)
	}
	http.DefaultClient.CloseIdleConnections()
	r15Wait(t, 5*time.Second, "goroutines of the closed worlds end", func() bool { return runtime.NumGoroutine() <= base+5 })
	t.Logf("goroutines %d -> %d", base, runtime.NumGoroutine())
}

// Settings change while work that uses them runs.
func TestBughuntR15BSettingsDuringWork(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	for name, change := range map[string]func(w *r15World) error{
		"provider deleted": func(w *r15World) error { return w.set.DeleteProvider(context.Background(), "fake") },
		"key cleared":      func(w *r15World) error { return w.set.ClearAPIKey(context.Background(), "fake") },
		"source off":       func(w *r15World) error { return w.src.SetSourceEnabled(context.Background(), "co0", false) },
		"new variant":      func(w *r15World) error { _, err := w.prof.CreateVariant(context.Background(), "other"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			w, _, _ := r15Setup(t, 2, 15)
			bg := context.Background()
			if _, err := w.coll.FetchAll(bg); err != nil {
				t.Fatal(err)
			}
			w.prov.delay = func() time.Duration { return 5 * time.Millisecond }
			w.start(t)
			ids := []int64{}
			for i := range 30 {
				ids = append(ids, int64(i+1))
			}
			if _, err := w.pipeSvc.ExtractJobs(bg, ids, false); err != nil {
				t.Fatal(err)
			}
			if err := w.matchSvc.Start(bg, ids, true, false); err != nil {
				t.Fatal(err)
			}
			r15Wait(t, 5*time.Second, "work", func() bool { return w.prov.count("job_extraction") > 3 })
			if err := change(w); err != nil {
				t.Fatal(err)
			}
			w.settle(t, 20*time.Second, "idle")
			w.invariants(t, 0)
			p := w.pipeSvc.Progress(bg)
			t.Logf("%s: %+v; answers %d/%d", name, p, w.prov.count("job_extraction"), w.prov.count("job_match"))
		})
	}
}

// Goroutines after many open, work, quit cycles, everything closed.
func TestBughuntR15BGoroutines(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	base := runtime.NumGoroutine()
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			w, _, srv := r15Setup(t, 3, 5)
			w.prov.delay = func() time.Duration { return 3 * time.Millisecond }
			w.start(t)
			_ = w.src.FetchAll()
			time.Sleep(60 * time.Millisecond)
			w.cancel()
			w.eng.Cancel()
			r15Wait(t, 5*time.Second, "stop", func() bool { return !w.eng.Active() && !w.coll.Progress().Running })
			srv.CloseClientConnections()
		})
	}
	n := 0
	for range 100 {
		if n = runtime.NumGoroutine(); n <= base+3 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	buf := make([]byte, 1<<16)
	t.Errorf("goroutines %d -> %d\n%s", base, n, buf[:runtime.Stack(buf, true)])
}

// Quit at random points of extraction and scoring, reopen, repeat until done.
// The provider counts only answers it returned before the quit reached it.
func TestBughuntR15BRandomQuit(t *testing.T) {
	var buf r15Log
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	bg := context.Background()
	twice, prompts := 0, 0
	for seed := int64(1); seed <= 15; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		w, _, srv := r15Setup(t, 2, 10)
		if _, err := w.coll.FetchAll(bg); err != nil {
			t.Fatal(err)
		}
		w.prov.delay = func() time.Duration { return time.Duration(1+rand.Intn(10)) * time.Millisecond }
		ids := []int64{}
		for i := range 20 {
			ids = append(ids, int64(i+1))
		}
		w.start(t)
		if _, err := w.pipeSvc.ExtractJobs(bg, ids, false); err != nil {
			t.Fatal(err)
		}
		if err := w.matchSvc.Start(bg, ids, true, false); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			time.Sleep(time.Duration(rnd.Intn(60)) * time.Millisecond)
			w.cancel()
			w.eng.Cancel()
			r15Wait(t, 5*time.Second, "stop", func() bool { return !w.eng.Active() })
			time.Sleep(30 * time.Millisecond)
			w.st.Close()
			w = r15Open(t, w.dir, srv, w.prov, 2)
			w.start(t)
		}
		w.settle(t, 20*time.Second, fmt.Sprintf("seed %d idle", seed))
		w.invariants(t, seed)
		var done int
		_ = w.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE extraction_status='done'`).Scan(&done)
		if done != 20 {
			t.Errorf("seed %d: %d of 20 analysed after the restarts", seed, done)
		}
		w.prov.mu.Lock()
		for _, n := range w.prov.paid {
			prompts++
			if n > 1 {
				twice++
			}
		}
		w.prov.mu.Unlock()
		w.cancel()
		time.Sleep(20 * time.Millisecond)
		w.st.Close()
	}
	t.Logf("%d of %d prompts answered more than once", twice, prompts)
	if strings.Contains(buf.String(), "locked") {
		t.Error("database is locked in the log")
	}
}

type r15Log struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *r15Log) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *r15Log) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// The same call twice at once.
func TestBughuntR15BDoubleCalls(t *testing.T) {
	bg := context.Background()
	w, _, _ := r15Setup(t, 2, 5)
	if _, err := w.coll.FetchAll(bg); err != nil {
		t.Fatal(err)
	}
	w.prov.delay = func() time.Duration { return 10 * time.Millisecond }
	w.start(t)
	twice := func(name string, f func() error) (ok int) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() { defer wg.Done(); errs[i] = f() }()
		}
		wg.Wait()
		for _, e := range errs {
			if e == nil {
				ok++
			}
		}
		t.Logf("%s: %v", name, errs)
		return
	}
	ids := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	twice("extract", func() error { _, err := w.pipeSvc.ExtractJobs(bg, ids, false); return err })
	w.settle(t, 10*time.Second, "idle")
	if n := w.prov.count("job_extraction"); n != 10 {
		t.Errorf("10 jobs, %d extraction answers", n)
	}
	twice("match", func() error { return w.matchSvc.Start(bg, ids, true, false) })
	w.settle(t, 10*time.Second, "idle")
	if n := w.prov.count("job_match"); n != 10 {
		t.Errorf("10 jobs, %d match answers", n)
	}
	twice("fetch", w.src.FetchAll)
	w.settle(t, 10*time.Second, "idle")
	twice("fetch company", func() error { return w.src.FetchCompany("co0") })
	w.settle(t, 10*time.Second, "idle")
	if n := twice("add company", func() error { _, err := w.src.AddCompany(bg, "Örnek Ltd", model.ATSLever, "ornekltd", ""); return err }); n != 1 {
		t.Errorf("company added %d times", n)
	}
	twice("autopilot", func() error { _, err := w.ap.Run(bg, "manual"); return err })
	p, _ := w.file.Load()
	twice("profile", func() error {
		c := *p
		if r := w.prof.Save(bg, c); !r.OK {
			return errors.New(r.Error)
		}
		return nil
	})
	if q, err := w.file.Load(); err != nil || q.Basics.Name != p.Basics.Name {
		t.Errorf("profile after double save: %v", err)
	}
	dest := filepath.Join(w.dir, "out.zip")
	twice("export", func() error { _, err := backup.Export(bg, w.st.DB(), w.dir, "t", dest); return err })
	if _, err := backup.StageImport(dest, t.TempDir()); err != nil {
		t.Logf("double export to one file leaves a broken archive: %v", err)
	}
	w.invariants(t, 0)
}
