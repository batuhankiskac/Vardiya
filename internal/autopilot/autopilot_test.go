package autopilot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var ctx = context.Background()

// fakeProv answers every rerank with a "met Go" rubric (score 75).
type fakeProv struct {
	mu    sync.Mutex
	calls int
}

func (f *fakeProv) ID() string         { return "fake" }
func (f *fakeProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (f *fakeProv) NativeSchema() bool { return true }
func (f *fakeProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (f *fakeProv) Complete(_ context.Context, r llm.Request) (llm.Response, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	cite, status := `"skill.go"`, "met"
	if !strings.Contains(r.User, "[skill.go]") {
		cite, status = "", "unknown"
	}
	txt := fmt.Sprintf(`{"requirements":[
	 {"text":"Go","weight":"must","weight_source":"stated","status":"%s","fact_ids":[%s],"note":"Go biliyor"},
	 {"text":"Kubernetes","weight":"nice","weight_source":"stated","status":"not_met","fact_ids":[],"note":"yok"}],
	 "verdict_tr":"Uygun görünüyor.","gaps":["Kubernetes"]}`, status, cite)
	return llm.Response{Text: txt, Provider: "fake", Model: "fake-1"}, nil
}

// fakeExtractor records queued ids and marks them "queued" like the pipeline.
type fakeExtractor struct {
	st    *store.Store
	mu    sync.Mutex
	calls [][]int64
	err   error
}

func (f *fakeExtractor) EnqueueExtraction(c context.Context, ids []int64, _ bool, _ int) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.mu.Lock()
	f.calls = append(f.calls, append([]int64(nil), ids...))
	f.mu.Unlock()
	for _, id := range ids {
		_ = f.st.SetExtractionStatus(c, id, model.ExtractionQueued, "")
	}
	return len(ids), nil
}

func (f *fakeExtractor) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		n += len(c)
	}
	return n
}

// complete finishes the extraction of ids as the pipeline workers would.
func (f *fakeExtractor) complete(t *testing.T, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		if err := f.st.ApplyExtraction(ctx, id, store.Patch{Summary: "özet"}, "2026-12-16T09:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
}

type env struct {
	t      *testing.T
	st     *store.Store
	run    *Runner
	ext    *fakeExtractor
	prov   *fakeProv
	eng    *match.Engine
	prof   *profile.Profile
	clock  time.Time
	sent   []string
	ids    map[string]int64
	notify func(title, body string) error
}

func (e *env) now() time.Time { return e.clock }

// newEnv builds a store with one relevant and several irrelevant new jobs and
// a runner over the real match engine with a fake provider.
func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	prov := &fakeProv{}
	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, prov: prov, prof: prof, ids: map[string]int64{},
		clock: time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)} // 09:00 Istanbul
	e.eng = match.NewEngine(st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
	e.eng.Now, e.eng.Workers = e.now, 1
	e.ext = &fakeExtractor{st: st}
	e.run = New(st, func() (*profile.Profile, error) { return e.prof, nil }, e.ext, e.eng)
	e.run.Now = e.now
	e.run.Notify = func(title, body string) error {
		if e.notify != nil {
			if err := e.notify(title, body); err != nil {
				return err
			}
		}
		e.sent = append(e.sent, title+"|"+body)
		return nil
	}
	return e
}

func mkJob(title, company, city string, et model.EmploymentType, role, desc string) model.Job {
	return model.Job{CanonicalKey: company + "|" + title, Source: model.ATSLever, SourceID: title, URL: "https://x/" + title,
		Title: title, Company: company, CompanySlug: company, City: city, Country: "TR", LocationText: city, Remote: model.RemoteOnsite,
		EmploymentType: et, RoleCategory: role, DescriptionText: desc,
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: title, URL: "https://x/" + title}}}
}

// seed inserts the standard jobs first seen at seenAt and remembers their ids by title.
func (e *env) seed(seenAt string, jobs ...model.Job) {
	e.t.Helper()
	ids, _, err := e.st.UpsertJobs(ctx, seenAt, jobs)
	if err != nil {
		e.t.Fatal(err)
	}
	for i, j := range jobs {
		e.ids[j.Title] = ids[i]
	}
}

func standardJobs() []model.Job {
	return []model.Job{
		mkJob("Backend Developer Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."),
		mkJob("Go Engineer Intern", "Beta", "İstanbul", model.EmploymentInternship, "software", "We build backend services in Go and PostgreSQL. Interns welcome, Docker is a plus."),
		mkJob("Marketing Intern", "Gamma", "İstanbul", model.EmploymentInternship, "business", "Sosyal medya kampanyaları ve içerik üretimi için stajyer aranıyor."),
		mkJob("Senior Platform Engineer", "Delta", "İstanbul", model.EmploymentFullTime, "software", "Senior engineer for our platform team with ten years of Go and Kubernetes."),
		mkJob("Intern in Ankara", "Eps", "Ankara", model.EmploymentInternship, "software", "Go backend internship in Ankara, onsite."),
	}
}

func (e *env) enable(s Settings) {
	e.t.Helper()
	s.Enabled = true
	if _, err := SaveSettings(ctx, e.st, s, e.clock); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) stage(title string) string {
	e.t.Helper()
	var s string
	if err := e.st.DB().QueryRow(`SELECT stage FROM autopilot_jobs WHERE job_id = ?`, e.ids[title]).Scan(&s); err != nil {
		return "(none)"
	}
	return s
}

func (e *env) mustRun(trigger string) RunReport {
	e.t.Helper()
	rep, err := e.run.Run(ctx, trigger)
	if err != nil {
		e.t.Fatalf("run: %v (%+v)", err, rep)
	}
	return rep
}

func TestDisabledAndOnlyNewJobs(t *testing.T) {
	e := newEnv(t)
	e.seed("2026-12-01T00:00:00Z", standardJobs()...) // old database content
	if _, err := e.run.Run(ctx, "manual"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled: err = %v", err)
	}
	if got := LoadSettings(ctx, e.st); got.Enabled || got.MaxExtractPerDay != 40 || got.MaxRerankPerDay != 15 {
		t.Fatalf("defaults = %+v", got)
	}
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	rep := e.mustRun("manual")
	if rep.NewJobs != 0 || e.ext.total() != 0 {
		t.Errorf("jobs older than the enable time must not be touched: %+v", rep)
	}
}

func TestFunnelSelectionExtractionRerankNotify(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)

	// Run 1: cheap local filters only; the two plausible jobs go to extraction.
	rep := e.mustRun("fetch")
	if rep.NewJobs != 5 || rep.Plausible != 2 || rep.Skipped != 3 || rep.ExtractCalls != 2 {
		t.Fatalf("run 1 = %+v", rep)
	}
	for title, want := range map[string]string{
		"Backend Developer Intern": StageExtracting, "Go Engineer Intern": StageExtracting,
		"Marketing Intern": StageSkipped, "Senior Platform Engineer": StageSkipped, "Intern in Ankara": StageSkipped,
	} {
		if got := e.stage(title); got != want {
			t.Errorf("%s stage = %s, want %s", title, got, want)
		}
	}
	if e.prov.calls != 0 {
		t.Errorf("no rerank before extraction finished: %d calls", e.prov.calls)
	}

	// Extraction still running: another run changes nothing and spends nothing.
	if rep := e.mustRun("tick"); rep.ExtractCalls != 0 || rep.RerankCalls != 0 {
		t.Errorf("idle tick = %+v", rep)
	}

	// Extraction finished in the background: rerank, then one notification.
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	rep = e.mustRun("tick")
	if rep.RerankCalls != 2 || rep.Notified != 2 {
		t.Fatalf("run 3 = %+v", rep)
	}
	if e.prov.calls != 2 {
		t.Errorf("provider calls = %d, want 2", e.prov.calls)
	}
	if len(e.sent) != 1 || !strings.HasPrefix(e.sent[0], "2 yeni uygun ilan|") {
		t.Fatalf("notifications = %q", e.sent)
	}
	if e.stage("Backend Developer Intern") != StageRanked {
		t.Errorf("stage = %s", e.stage("Backend Developer Intern"))
	}

	// Running again, or after a "restart" (new Runner on the same database),
	// must never announce the same jobs twice.
	e.mustRun("tick")
	again := New(e.st, func() (*profile.Profile, error) { return e.prof, nil }, e.ext, e.eng)
	again.Now, again.Notify = e.now, e.run.Notify
	if _, err := again.Run(ctx, "start"); err != nil {
		t.Fatal(err)
	}
	if len(e.sent) != 1 {
		t.Errorf("duplicate notification: %q", e.sent)
	}
	if e.prov.calls != 2 {
		t.Errorf("ranked jobs were reranked again: %d calls", e.prov.calls)
	}
}

func TestNoDuplicateNotificationAfterFailedSend(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"])

	fail := true
	e.notify = func(string, string) error {
		if fail {
			return errors.New("izin yok")
		}
		return nil
	}
	if rep := e.mustRun("tick"); rep.Notified != 0 || len(e.sent) != 0 {
		t.Fatalf("failed send must not count: %+v", rep)
	}
	// The failed job stays unannounced; a send inside the back-off is skipped...
	fail = false
	if rep := e.mustRun("tick"); rep.Notified != 0 {
		t.Errorf("back-off ignored: %+v", rep)
	}
	// ...and after the back-off it goes out exactly once.
	e.clock = e.clock.Add(11 * time.Minute)
	e.mustRun("tick")
	e.mustRun("tick")
	if len(e.sent) != 1 {
		t.Errorf("notifications = %q", e.sent)
	}
}

func TestNotifyRespectsThresholdAndSetting(t *testing.T) {
	e := newEnv(t)
	if err := match.SaveSettings(ctx, e.st, match.Settings{TopN: 40, Threshold: 90, RerankClass: llm.ClassBulk, Embedding: match.EmbeddingConfig{Mode: "auto"}}); err != nil {
		t.Fatal(err)
	}
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"])
	rep := e.mustRun("tick")
	if rep.RerankCalls != 1 || rep.Notified != 0 || len(e.sent) != 0 {
		t.Errorf("score 75 is under the threshold 90: %+v sent=%q", rep, e.sent)
	}
	if e.run.HasWork(ctx) {
		t.Errorf("a below-threshold job must not keep the loop busy")
	}
}

func TestExtractionBudgetAcrossIstanbulDays(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 1, MaxRerankPerDay: 15, RerankTopK: 10, Notify: false})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)

	// 23:30 Istanbul: only one of the two candidates fits the cap of 1.
	e.clock = time.Date(2026, 12, 16, 20, 30, 0, 0, time.UTC)
	if rep := e.mustRun("fetch"); rep.ExtractCalls != 1 {
		t.Fatalf("day 1 = %+v", rep)
	}
	if rep := e.mustRun("tick"); rep.ExtractCalls != 0 {
		t.Fatalf("cap reached, nothing more today: %+v", rep)
	}
	st := e.run.Status(ctx)
	if st.Extract.Used != 1 || st.Extract.Left != 0 || st.Waiting == "" || st.Day != "2026-12-16" {
		t.Errorf("status = %+v", st)
	}
	// 00:05 Istanbul on the 17th is still the 16th in UTC, but a new budget day.
	e.clock = time.Date(2026, 12, 16, 21, 5, 0, 0, time.UTC)
	if rep := e.mustRun("tick"); rep.ExtractCalls != 1 {
		t.Fatalf("day 2 = %+v", rep)
	}
	if got := e.run.Status(ctx); got.Day != "2026-12-17" || got.Extract.Used != 1 {
		t.Errorf("day 2 status = %+v", got)
	}
	if e.ext.total() != 2 {
		t.Errorf("queued %d, want 2", e.ext.total())
	}
}

func TestBudgetBoundariesAndRelease(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := time.Date(2026, 12, 16, 20, 59, 0, 0, time.UTC) // 23:59 Istanbul
	b := &Budget{DB: st.DB(), Now: func() time.Time { return clock }}

	r, err := b.Reserve(ctx, ClassRerank, 5, 3)
	if err != nil || r.Granted != 3 || r.Day != "2026-12-16" {
		t.Fatalf("reserve = %+v %v", r, err)
	}
	if r2, _ := b.Reserve(ctx, ClassRerank, 1, 3); r2.Granted != 0 {
		t.Errorf("over the cap: %+v", r2)
	}
	if r3, _ := b.Reserve(ctx, ClassExtract, 2, 3); r3.Granted != 2 {
		t.Errorf("classes are independent: %+v", r3)
	}
	// Two minutes later it is the next budget day, with a fresh allowance.
	clock = clock.Add(2 * time.Minute)
	r4, _ := b.Reserve(ctx, ClassRerank, 2, 3)
	if r4.Granted != 2 || r4.Day != "2026-12-17" {
		t.Fatalf("next day = %+v", r4)
	}
	// A refund goes back to the day it was taken from, not to "today".
	if err := b.Release(ctx, r, 2); err != nil {
		t.Fatal(err)
	}
	if u, _ := b.Used(ctx, ClassRerank, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)); u != 1 {
		t.Errorf("16th used = %d, want 1", u)
	}
	if u, _ := b.Used(ctx, ClassRerank, clock); u != 2 {
		t.Errorf("17th used = %d, want 2", u)
	}
	// Releasing more than was granted is clamped.
	_ = b.Release(ctx, r4, 99)
	if u, _ := b.Used(ctx, ClassRerank, clock); u != 0 {
		t.Errorf("17th used after full release = %d", u)
	}
}

func TestRerankBudgetAndTopK(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 3, RerankTopK: 2, Notify: false})
	var jobs []model.Job
	for i := 0; i < 5; i++ {
		jobs = append(jobs, mkJob(fmt.Sprintf("Go Backend Intern %d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software",
			"Go ve PostgreSQL ile backend servisleri geliştirecek stajyer aranıyor, Go şart."))
	}
	e.seed("2026-12-16T06:30:00Z", jobs...)
	e.mustRun("fetch")
	for _, j := range jobs {
		e.ext.complete(t, e.ids[j.Title])
	}
	// K = 2 per run; the daily cap of 3 stops the second run after one more call.
	if rep := e.mustRun("tick"); rep.RerankCalls != 2 {
		t.Fatalf("first run = %+v", rep)
	}
	if rep := e.mustRun("tick"); rep.RerankCalls != 1 {
		t.Fatalf("second run = %+v", rep)
	}
	if rep := e.mustRun("tick"); rep.RerankCalls != 0 {
		t.Fatalf("third run must be blocked by the cap: %+v", rep)
	}
	if e.prov.calls != 3 {
		t.Errorf("provider calls = %d, want 3", e.prov.calls)
	}
	if st := e.run.Status(ctx); st.Rerank.Used != 3 || st.Rerank.Left != 0 || st.Funnel.Ready != 2 {
		t.Errorf("status = %+v", st)
	}
	// Next Istanbul day: the remaining two are done.
	e.clock = e.clock.Add(24 * time.Hour)
	if rep := e.mustRun("tick"); rep.RerankCalls != 2 {
		t.Fatalf("next day = %+v", rep)
	}
}

func TestResumeAfterRestart(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: false})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.mustRun("fetch")
	if e.stage("Backend Developer Intern") != StageExtracting {
		t.Fatal("expected extracting")
	}
	// "Restart": a brand new runner; the queue finished while the app was closed.
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	fresh := New(e.st, func() (*profile.Profile, error) { return e.prof, nil }, &fakeExtractor{st: e.st}, e.eng)
	fresh.Now = e.now
	if !fresh.HasWork(ctx) {
		t.Fatal("unfinished funnel must report work")
	}
	rep, err := fresh.Run(ctx, "start")
	if err != nil || rep.RerankCalls != 2 || rep.ExtractCalls != 0 {
		t.Fatalf("resume = %+v %v", rep, err)
	}
	if fresh.HasWork(ctx) {
		t.Error("nothing left to do")
	}
	if e.run.Status(ctx).LastRun == nil {
		t.Error("run log missing")
	}
}

func TestBusyAndForeignQueueDeferWork(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: false})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)

	e.run.Busy = func() string { return "kaynak çekimi sürüyor" }
	rep := e.mustRun("fetch")
	if rep.ExtractCalls != 0 || e.ext.total() != 0 || rep.Plausible != 2 || !strings.Contains(rep.Summary(), "sonra denenecek") {
		t.Fatalf("busy run = %+v", rep)
	}
	e.run.Busy = nil

	// Someone else's extraction batch is running: wait for it.
	if _, err := e.st.Enqueue(ctx, pipeline.KindExtract, store.QueueKey(pipeline.KindExtract, 999), `{"jobId":999}`, 0); err != nil {
		t.Fatal(err)
	}
	if rep := e.mustRun("tick"); rep.ExtractCalls != 0 || e.ext.total() != 0 {
		t.Fatalf("foreign queue: %+v", rep)
	}
}

func TestExtractionProviderMissingRefundsBudget(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 5, MaxRerankPerDay: 15, RerankTopK: 10, Notify: false})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.ext.err = errors.New("sağlayıcı seçilmemiş")
	rep := e.mustRun("fetch")
	if rep.ExtractCalls != 0 || e.run.Status(ctx).Extract.Used != 0 {
		t.Fatalf("a failed enqueue must not spend budget: %+v", rep)
	}
	if e.stage("Backend Developer Intern") != StageCandidate {
		t.Errorf("stage = %s", e.stage("Backend Developer Intern"))
	}
	e.ext.err = nil
	if rep := e.mustRun("tick"); rep.ExtractCalls != 2 {
		t.Errorf("retry = %+v", rep)
	}
}

func TestKeywordScore(t *testing.T) {
	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	terms := profileTerms(prof)
	if len(terms) == 0 {
		t.Fatal("no profile terms")
	}
	good := model.Job{Title: "Go Backend Intern", DescriptionText: "PostgreSQL ve Go ile çalışacaksın"}
	bad := model.Job{Title: "Sosyal Medya Uzmanı", DescriptionText: "Instagram kampanyaları yönetmek"}
	sg, okg := KeywordScore(terms, good)
	sb, okb := KeywordScore(terms, bad)
	if !okg || okb || sg <= sb {
		t.Errorf("good=%v/%v bad=%v/%v", sg, okg, sb, okb)
	}
	// A profile with no skills and roles cannot judge: everything passes.
	if _, ok := KeywordScore(map[string]bool{}, bad); !ok {
		t.Error("empty terms must let jobs through")
	}
}

func TestSaveSettingsValidationAndEnabledAt(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)
	if _, err := SaveSettings(ctx, st, Settings{MaxExtractPerDay: -1, MaxRerankPerDay: 1, RerankTopK: 1}, now); err == nil {
		t.Error("negative cap accepted")
	}
	if _, err := SaveSettings(ctx, st, Settings{MaxExtractPerDay: 1, MaxRerankPerDay: 1, RerankTopK: 0}, now); err == nil {
		t.Error("topK 0 accepted")
	}
	s, err := SaveSettings(ctx, st, Settings{Enabled: true, EnabledAt: "2000-01-01T00:00:00Z", MaxExtractPerDay: 1, MaxRerankPerDay: 1, RerankTopK: 1}, now)
	if err != nil || s.EnabledAt != model.FormatTime(now) {
		t.Fatalf("EnabledAt = %q, %v (client value must be ignored)", s.EnabledAt, err)
	}
	// Saving again while enabled keeps the original start; off then on moves it.
	later := now.Add(time.Hour)
	s, _ = SaveSettings(ctx, st, Settings{Enabled: true, MaxExtractPerDay: 2, MaxRerankPerDay: 1, RerankTopK: 1}, later)
	if s.EnabledAt != model.FormatTime(now) {
		t.Errorf("EnabledAt moved while on: %q", s.EnabledAt)
	}
	_, _ = SaveSettings(ctx, st, Settings{Enabled: false, MaxExtractPerDay: 2, MaxRerankPerDay: 1, RerankTopK: 1}, later)
	s, _ = SaveSettings(ctx, st, Settings{Enabled: true, MaxExtractPerDay: 2, MaxRerankPerDay: 1, RerankTopK: 1}, later.Add(time.Hour))
	if s.EnabledAt != model.FormatTime(later.Add(time.Hour)) {
		t.Errorf("EnabledAt after re-enable: %q", s.EnabledAt)
	}
}
