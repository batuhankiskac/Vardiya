package pipeline

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

const posting = `Backend Developer Intern at Acme.
Başvurular 31.12.2026 tarihine kadar açıktır.
Üniversitenin 3. veya 4. sınıf öğrencisi olmalısın.
Haftada 3 gün ofisten çalışma. Python ve SQL bilmek şart, Docker bilmek artı.
Genel not ortalaması en az 2.50 olmalı.`

func goodAnswer() string {
	return `{"employment_type":"internship","remote":"onsite","city":"Ankara","country":"tr","deadline":"2026-12-31",
	"language":"tr","role_category":"software","seniority":"intern",
	"skills_required":["Python","SQL","python"],"skills_nice":["Docker"],
	"requirements":{"class_years":"3-4. sınıf","gpa_min":2.5,"graduation_window":null,"languages":[],"other":[]},
	"summary_tr":"Ankara'da backend stajı.",
	"salary_text":null,
	"evidence":[{"field":"deadline","quote":"31.12.2026 tarihine kadar"},{"field":"class_years","quote":"3. veya 4. sınıf"},
	            {"field":"gpa_min","quote":"en az 2.50"},{"field":"remote","quote":"hybrid work from anywhere"}]}`
}

// Moved here from the store's TestMergeExtractionRules (FAZ 6C): validating
// the LLM's role category is the calling layer's job — BuildPatch drops
// values outside roles.All, so the store never sees an invalid category.
func TestBuildPatchRoleCategoryValidated(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	var e Extraction
	e.RoleCategory = "wizard"
	p, _ := BuildPatch(e, posting, now)
	if p.RoleCategory != "" {
		t.Errorf("invalid role category accepted: %q", p.RoleCategory)
	}
	e.RoleCategory = "software"
	p, _ = BuildPatch(e, posting, now)
	if p.RoleCategory != "software" {
		t.Errorf("valid role category dropped: %q", p.RoleCategory)
	}
}

func TestBuildPatch_EvidenceRules(t *testing.T) {
	var e Extraction
	if err := json.Unmarshal([]byte(goodAnswer()), &e); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	p, dropped := BuildPatch(e, "Acme\n"+posting, now)

	if p.EmploymentType != model.EmploymentInternship || p.City != "Ankara" || p.Country != "TR" || p.Language != "tr" ||
		p.RoleCategory != "software" || p.Seniority != "intern" || p.Summary == "" {
		t.Errorf("patch = %+v", p)
	}
	// 31 Dec 2026 end of day in UTC+3 is 20:59:59Z.
	if p.DeadlineAt != "2026-12-31T20:59:59Z" {
		t.Errorf("deadline = %q", p.DeadlineAt)
	}
	if p.Requirements.ClassYears != "3-4. sınıf" || p.Requirements.GPAMin != 2.5 {
		t.Errorf("requirements = %+v", p.Requirements)
	}
	if len(p.SkillsRequired) != 2 || p.SkillsRequired[0] != "Python" {
		t.Errorf("skills must be de-duplicated: %v", p.SkillsRequired)
	}
	// "remote" has an invented quote: the value must be dropped, not trusted.
	if p.Remote != "" || len(dropped) != 1 || dropped[0] != "remote" {
		t.Errorf("remote=%q dropped=%v", p.Remote, dropped)
	}
	fields := map[string]bool{}
	for _, ev := range p.Evidence {
		fields[ev.Field] = true
	}
	if !fields["deadline"] || !fields["class_years"] || !fields["gpa_min"] || fields["remote"] {
		t.Errorf("evidence = %+v", p.Evidence)
	}

	// A value without any quote is dropped; "unknown"/null stay empty.
	e.Evidence = nil
	p, dropped = BuildPatch(e, posting, now)
	if p.DeadlineAt != "" || p.Requirements.ClassYears != "" || p.Requirements.GPAMin != 0 || len(dropped) < 3 {
		t.Errorf("unverified values must be dropped: %+v dropped=%v", p, dropped)
	}
	// Absurd deadline years are rejected even with evidence.
	e2 := e
	d := "2031-01-01"
	e2.Deadline = &d
	e2.Evidence = append(e2.Evidence, struct {
		Field string `json:"field"`
		Quote string `json:"quote"`
	}{"deadline", "31.12.2026"})
	if p, _ := BuildPatch(e2, posting, now); p.DeadlineAt != "" {
		t.Errorf("far-future deadline accepted: %q", p.DeadlineAt)
	}
}

func TestExtractionSchemaAndPromptCompile(t *testing.T) {
	if err := llm.ValidateSchema(extractionSchema, json.RawMessage(goodAnswer())); err != nil {
		t.Fatalf("good answer rejected by the schema: %v", err)
	}
	bad := strings.Replace(goodAnswer(), `"remote":"onsite"`, `"remote":"maybe"`, 1)
	if err := llm.ValidateSchema(extractionSchema, json.RawMessage(bad)); err == nil {
		t.Fatal("enum violation accepted")
	}
	if err := validateExtraction(json.RawMessage(strings.Replace(goodAnswer(), `"summary_tr":"Ankara'da backend stajı."`, `"summary_tr":" "`, 1))); err == nil {
		t.Fatal("empty summary accepted")
	}
	p := BuildPrompt(store.ExtractionInput{Title: "T", Company: "C", Description: "desc", Structured: map[string]string{"city": "İstanbul"}})
	if !strings.Contains(p, "city=İstanbul") || !strings.Contains(p, "desc") {
		t.Errorf("prompt = %q", p)
	}
}

// fakeLLM answers every request with fn.
type fakeLLM struct {
	mu    sync.Mutex
	calls int
	fn    func(n int) (llm.Response, error)
}

func (f *fakeLLM) ID() string         { return "fake" }
func (f *fakeLLM) Kind() llm.Kind     { return llm.KindOpenAI }
func (f *fakeLLM) NativeSchema() bool { return true }
func (f *fakeLLM) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (f *fakeLLM) Complete(ctx context.Context, r llm.Request) (llm.Response, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	f.mu.Unlock()
	return f.fn(n)
}

func setup(t *testing.T, fp *fakeLLM) (*Pipeline, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	_ = st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"})
	m := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return fp, nil }
	_ = m.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"})
	p := New(st, m)
	p.RetryDelay = time.Millisecond
	return p, st
}

func addJob(t *testing.T, st *store.Store, id, title string) int64 {
	t.Helper()
	j := model.Job{
		CanonicalKey: "acme|" + id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: title, Company: "Acme", CompanySlug: "acme",
		Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, DescriptionText: posting, RoleCategory: "other",
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}},
	}
	ids, _, err := st.UpsertJobs(context.Background(), "2026-12-16T10:00:00Z", []model.Job{j})
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestPipeline_ExtractsAndAppliesWithoutOverwritingUserEdits(t *testing.T) {
	fp := &fakeLLM{fn: func(int) (llm.Response, error) {
		return llm.Response{Text: goodAnswer(), Usage: llm.Usage{In: 100, Out: 50}}, nil
	}}
	p, st := setup(t, fp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := addJob(t, st, "1", "Backend Developer Intern")
	// The user pinned the city before extraction ran.
	if err := st.SetUserField(ctx, id, "city", "İzmir"); err != nil {
		t.Fatal(err)
	}
	var events []model.PipelineProgress
	var mu sync.Mutex
	p.Emit = func(pr model.PipelineProgress) { mu.Lock(); events = append(events, pr); mu.Unlock() }
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := p.EnqueueExtraction(ctx, []int64{id}, false, 0)
	if err != nil || n != 1 {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	waitFor(t, "extraction", func() bool { j, _ := st.GetJob(ctx, id); return j.ExtractionStatus == model.ExtractionDone })

	j, _ := st.GetJob(ctx, id)
	if j.City != "İzmir" || j.FieldSrc["city"] != "user" {
		t.Errorf("user edit overwritten: city=%q src=%v", j.City, j.FieldSrc)
	}
	if j.EmploymentType != model.EmploymentInternship || j.Country != "TR" || j.RoleCategory != "software" ||
		j.DeadlineAt != "2026-12-31T20:59:59Z" || j.Requirements.ClassYears != "3-4. sınıf" || j.Summary == "" ||
		len(j.SkillsRequired) != 2 || len(j.SkillsNice) != 1 || j.ExtractedAt == "" {
		t.Errorf("job = %+v", j)
	}
	if j.Remote != model.RemoteUnknown {
		t.Errorf("remote without verified evidence must stay unknown, got %q", j.Remote)
	}
	if j.FieldSrc["employment_type"] != "llm" {
		t.Errorf("fieldSrc = %v", j.FieldSrc)
	}
	// The job is saved before the queue item is closed and the last event is sent.
	waitFor(t, "last progress event", func() bool { mu.Lock(); defer mu.Unlock(); return len(events) > 0 && !events[len(events)-1].Active })
	mu.Lock()
	snapshot := append([]model.PipelineProgress(nil), events...)
	mu.Unlock()
	sawActive, last := false, snapshot[len(snapshot)-1]
	for _, e := range snapshot {
		sawActive = sawActive || e.Active
	}
	if !sawActive || last.Active || last.Done != 1 || last.Total != 1 {
		t.Errorf("progress events: sawActive=%v last=%+v", sawActive, last)
	}

	// A board refresh must not undo what the extraction/user decided.
	refreshed := model.Job{CanonicalKey: "acme|1", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Backend Developer Intern",
		Company: "Acme", CompanySlug: "acme", City: "Berlin", Country: "DE", Remote: model.RemoteUnknown, EmploymentType: model.EmploymentFullTime,
		DescriptionText: posting, RoleCategory: "other", Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://x/1"}}}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-17T10:00:00Z", []model.Job{refreshed}); err != nil {
		t.Fatal(err)
	}
	j2, _ := st.GetJob(ctx, id)
	if j2.City != "İzmir" || j2.Country != "TR" || j2.EmploymentType != model.EmploymentInternship || j2.RoleCategory != "software" {
		t.Errorf("collector overwrote protected fields: %+v", j2)
	}
	// Re-extraction is served from the LLM cache (no second model call).
	fp.mu.Lock()
	calls := fp.calls
	fp.mu.Unlock()
	if n, _ := p.EnqueueExtraction(ctx, []int64{id}, true, 0); n != 1 {
		t.Fatalf("force enqueue = %d", n)
	}
	waitFor(t, "second run", func() bool { pr := p.Progress(ctx); return !pr.Active && pr.Done == 1 })
	fp.mu.Lock()
	defer fp.mu.Unlock()
	if fp.calls != calls {
		t.Errorf("provider called again (%d -> %d): cache not used", calls, fp.calls)
	}
}

func TestPipeline_RetryThenFail(t *testing.T) {
	fp := &fakeLLM{fn: func(int) (llm.Response, error) { return llm.Response{}, &llm.APIError{Status: 500, Message: "boom"} }}
	p, st := setup(t, fp)
	p.LLM.MaxAttempts = 1
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := addJob(t, st, "1", "Dev")
	_ = p.Start(ctx)
	if _, err := p.EnqueueExtraction(ctx, []int64{id}, false, 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "failure", func() bool { j, _ := st.GetJob(ctx, id); return j.ExtractionStatus == model.ExtractionFailed })
	j, _ := st.GetJob(ctx, id)
	if !strings.Contains(j.ExtractionError, "boom") {
		t.Errorf("error = %q", j.ExtractionError)
	}
	fp.mu.Lock()
	defer fp.mu.Unlock()
	if fp.calls != 3 {
		t.Errorf("calls = %d, want 3 queue attempts", fp.calls)
	}
}

func TestPipeline_NoProviderConfigured(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
	_, err := p.EnqueueExtraction(context.Background(), []int64{1}, false, 0)
	if err == nil || !llm.IsPermanent(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestQueueResumesAfterRestart(t *testing.T) {
	fp := &fakeLLM{fn: func(int) (llm.Response, error) { return llm.Response{Text: goodAnswer()}, nil }}
	p, st := setup(t, fp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := addJob(t, st, "1", "Dev")
	if _, err := p.EnqueueExtraction(ctx, []int64{id}, false, 0); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash: the item was claimed (running) but never finished.
	it, ok, err := st.ClaimNext(ctx, time.Now())
	if err != nil || !ok || it.Attempts != 1 {
		t.Fatalf("claim: %+v %v %v", it, ok, err)
	}
	if _, ok, _ := st.ClaimNext(ctx, time.Now()); ok {
		t.Fatal("a running item must not be claimed again")
	}
	pend, run, _, _, _ := st.QueueCounts(ctx, store.KindExtract)
	if pend != 0 || run != 1 {
		t.Fatalf("before restart pending=%d running=%d", pend, run)
	}

	// "Restart": a fresh pipeline resets running items and finishes them.
	p2 := New(st, p.LLM)
	if err := p2.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "resumed extraction", func() bool { j, _ := st.GetJob(ctx, id); return j.ExtractionStatus == model.ExtractionDone })
}

func TestEnqueueDeduplicates(t *testing.T) {
	fp := &fakeLLM{fn: func(int) (llm.Response, error) { return llm.Response{Text: goodAnswer()}, nil }}
	p, st := setup(t, fp)
	ctx := context.Background()
	id := addJob(t, st, "1", "Dev")
	n1, _ := p.EnqueueExtraction(ctx, []int64{id}, false, 0)
	n2, _ := p.EnqueueExtraction(ctx, []int64{id}, false, 0)
	if n1 != 1 || n2 != 0 {
		t.Errorf("n1=%d n2=%d, want 1 and 0 (pending items are not duplicated)", n1, n2)
	}
}

func TestClipIsRuneSafe(t *testing.T) {
	if got := clip("ışığı çok güzel", 5); got != "ışığı" || !strings.Contains("ışığı çok güzel", got) {
		t.Errorf("clip = %q", got)
	}
	long := strings.Repeat("ş", 300)
	if got := clip(long, 100); len([]rune(got)) != 100 {
		t.Errorf("rune length = %d", len([]rune(got)))
	}
}

func TestBuildPatch_SalaryNeedsQuoteAndReadableAmount(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	text := "Backend Developer. Maaş: 45 bin TL net. Ek olarak prim."
	pick := func(q string) string {
		e := Extraction{Summary: "x", SalaryText: &q}
		p, _ := BuildPatch(e, text, now)
		return p.SalaryText
	}
	if got := pick("45 bin TL net"); got != "45 bin TL net" {
		t.Errorf("verbatim readable quote dropped: %q", got)
	}
	if got := pick("60 bin TL net"); got != "" {
		t.Errorf("invented quote kept: %q", got)
	}
	if got := pick("prim"); got != "" {
		t.Errorf("unreadable amount kept: %q", got)
	}
}
