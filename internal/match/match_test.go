package match

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var now = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func ex(t *testing.T) *profile.Profile {
	t.Helper()
	p, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func failedFilters(r model.HardFilterResult) string {
	var s []string
	for _, f := range r.Failed {
		s = append(s, f.Filter)
	}
	return strings.Join(s, ",")
}

func TestHardFilters(t *testing.T) {
	p := ex(t) // class year 4 in Dec 2026, graduates 2027, İstanbul, internship, English B2
	base := model.Job{EmploymentType: model.EmploymentInternship, City: "İstanbul", Remote: model.RemoteOnsite, RoleCategory: "software"}
	with := func(f func(j *model.Job)) model.Job {
		j := base
		f(&j)
		return j
	}
	cases := []struct {
		name string
		job  model.Job
		fail string
	}{
		{"all fine", base, ""},
		{"full time not wanted", with(func(j *model.Job) { j.EmploymentType = model.EmploymentFullTime }), "employment_type"},
		{"other city", with(func(j *model.Job) { j.City = "Ankara"; j.LocationText = "Ankara" }), "location"},
		{"remote ok", with(func(j *model.Job) { j.City = "Berlin"; j.Remote = model.RemoteRemote }), ""},
		{"remote one foreign country", with(func(j *model.Job) {
			j.LocationText = "Remote · India"
			j.Country = "IN"
			j.Remote = model.RemoteRemote
		}), FilterLocation},
		{"remote worldwide", with(func(j *model.Job) {
			j.LocationText = "Remote, Worldwide"
			j.Country = "US"
			j.Remote = model.RemoteRemote
		}), ""},
		{"remote Turkey", with(func(j *model.Job) { j.LocationText = "Remote"; j.Country = "TR"; j.Remote = model.RemoteRemote }), ""},
		{"city from location text", with(func(j *model.Job) { j.City = ""; j.LocationText = "Istanbul, Turkey" }), ""},
		{"unknown city never excludes", with(func(j *model.Job) { j.City = "" }), ""},
		{"business role", with(func(j *model.Job) { j.RoleCategory = "business" }), "role_category"},
		{"senior", with(func(j *model.Job) { j.Seniority = "senior" }), "seniority"},
		{"class year ok", with(func(j *model.Job) { j.Requirements.ClassYears = "3-4. sınıf" }), ""},
		{"class year not ok", with(func(j *model.Job) { j.Requirements.ClassYears = "2-3. sınıf" }), "class_year"},
		{"open ended", with(func(j *model.Job) { j.Requirements.ClassYears = "3. sınıf ve üzeri" }), ""},
		{"final year", with(func(j *model.Job) { j.Requirements.ClassYears = "son sınıf" }), ""},
		{"graduation ok", with(func(j *model.Job) { j.Requirements.GraduationWindow = "2026-2027 mezunları" }), ""},
		{"graduation not ok", with(func(j *model.Job) { j.Requirements.GraduationWindow = "2025 mezunu" }), "graduation"},
		{"language missing", with(func(j *model.Job) { j.Requirements.Languages = []string{"Almanca (iyi)"} }), "language"},
		{"language level ok", with(func(j *model.Job) { j.Requirements.Languages = []string{"İngilizce (iyi)"} }), ""},
		{"language far above", with(func(j *model.Job) { j.Requirements.Languages = []string{"İngilizce (C2)"} }), "language"},
		{"gpa too low", with(func(j *model.Job) { j.Requirements.GPAMin = 3.5 }), "gpa"},
		{"gpa fine", with(func(j *model.Job) { j.Requirements.GPAMin = 3.0 }), ""},
		{"deadline passed", with(func(j *model.Job) { j.DeadlineAt = "2026-12-01T20:59:59Z" }), "deadline"},
		{"deadline future", with(func(j *model.Job) { j.DeadlineAt = "2026-12-31T20:59:59Z" }), ""},
	}
	for _, c := range cases {
		r := HardFilters(p, c.job, now)
		if got := failedFilters(r); got != c.fail {
			t.Errorf("%s: failed=%q want %q (%+v)", c.name, got, c.fail, r)
		}
		if r.Passed != (c.fail == "") {
			t.Errorf("%s: Passed=%v", c.name, r.Passed)
		}
	}
	// Unknown is recorded, never a failure.
	r := HardFilters(p, model.Job{}, now)
	if !r.Passed || len(r.Unknown) == 0 {
		t.Errorf("empty job: %+v", r)
	}
}

// v0.8: an experienced job seeker in another profession and country.
func TestHardFiltersExperiencedProfile(t *testing.T) {
	p := ex(t)
	p.Preferences.CareerStage = profile.StageExperienced
	p.Preferences.EmploymentTypes = []string{"full_time"}
	p.Preferences.RoleCategories = []string{"business"} // legacy value, expanded
	p.Preferences.SeniorityLevels = []string{"mid", "senior"}
	p.Preferences.Cities = []string{"Berlin"}
	p.Preferences.RemoteOK = true
	p.Basics.Country = "DE"
	base := model.Job{EmploymentType: model.EmploymentFullTime, City: "Berlin", Remote: model.RemoteOnsite, RoleCategory: "finance-accounting", Seniority: "senior"}
	with := func(f func(j *model.Job)) model.Job {
		j := base
		f(&j)
		return j
	}
	cases := []struct {
		name string
		job  model.Job
		fail string
	}{
		{"all fine", base, ""},
		{"legacy business expands to legal", with(func(j *model.Job) { j.RoleCategory = "legal" }), ""},
		{"healthcare not wanted", with(func(j *model.Job) { j.RoleCategory = "healthcare" }), FilterRole},
		{"junior not wanted", with(func(j *model.Job) { j.Seniority = "junior" }), FilterSeniority},
		{"director not wanted", with(func(j *model.Job) { j.Seniority = "director" }), FilterSeniority},
		{"legacy staff counts as senior", with(func(j *model.Job) { j.Seniority = "staff" }), ""},
		{"unknown seniority passes", with(func(j *model.Job) { j.Seniority = "" }), ""},
		{"class year skipped", with(func(j *model.Job) { j.Requirements.ClassYears = "2. sınıf" }), ""},
		{"graduation skipped", with(func(j *model.Job) { j.Requirements.GraduationWindow = "2025 mezunu" }), ""},
		{"gpa skipped", with(func(j *model.Job) { j.Requirements.GPAMin = 3.9 }), ""},
		{"remote Germany from home DE", with(func(j *model.Job) {
			j.City, j.Country, j.LocationText, j.Remote = "", "DE", "Remote - Germany", model.RemoteRemote
		}), ""},
		{"remote Turkey only, home DE", with(func(j *model.Job) {
			j.City, j.Country, j.LocationText, j.Remote = "", "TR", "Remote - Türkiye", model.RemoteRemote
		}), FilterLocation},
		{"remote Europe, home DE", with(func(j *model.Job) {
			j.City, j.Country, j.LocationText, j.Remote = "", "NL", "Remote, Europe", model.RemoteRemote
		}), ""},
	}
	for _, c := range cases {
		r := HardFilters(p, c.job, now)
		if got := failedFilters(r); got != c.fail {
			t.Errorf("%s: failed=%q want %q (%+v)", c.name, got, c.fail, r)
		}
		for _, u := range r.Unknown {
			if u.Filter == FilterClassYear || u.Filter == FilterGPA || u.Filter == FilterGraduation {
				t.Errorf("%s: student filter reported for experienced profile: %+v", c.name, u)
			}
		}
	}
}

func TestParseClassYears(t *testing.T) {
	cases := []struct {
		in    string
		years []int
		final bool
		ok    bool
	}{
		{"3-4. sınıf", []int{3, 4}, false, true},
		{"3 ve 4. sınıf öğrencisi", []int{3, 4}, false, true},
		{"3. sınıf ve üzeri", []int{3, 4, 5, 6, 7}, false, true},
		{"Son sınıf öğrencisi", nil, true, true},
		{"2. sınıf", []int{2}, false, true},
		{"yeni mezun", nil, false, false},
		{"üniversite öğrencisi", nil, false, false},
	}
	for _, c := range cases {
		years, final, _, ok := ParseClassYears(c.in)
		if ok != c.ok || final != c.final || len(years) != len(c.years) {
			t.Errorf("%q: years=%v final=%v ok=%v", c.in, years, final, ok)
			continue
		}
		for _, y := range c.years {
			if !years[y] {
				t.Errorf("%q: missing year %d", c.in, y)
			}
		}
	}
}

func TestBM25AndTokens(t *testing.T) {
	if got := strings.Join(Tokens("C++ ve Node.js ile Yazılım Geliştirici"), " "); got != "cpp nodej softw devel" {
		t.Errorf("tokens = %q", got)
	}
	// Turkish posting words fold onto the English profile terms.
	tr, en := Tokens("yazılım mühendisliği stajyeri"), Tokens("software engineering intern")
	if tr[0] != en[0] || tr[1] != en[1] {
		t.Errorf("tr %v vs en %v", tr, en)
	}
	docs := [][]string{
		Tokens("Go backend developer: Go, PostgreSQL, REST APIs"),
		Tokens("Marketing intern: social media campaigns and content"),
		Tokens("Embedded C++ firmware engineer"),
	}
	bm := NewBM25(docs)
	q := QueryTerms([]string{"Go", "PostgreSQL", "REST"}, "backend developer", "")
	s0, s1, s2 := bm.Score(q, 0), bm.Score(q, 1), bm.Score(q, 2)
	if !(s0 > s1 && s0 > s2) || s1 != 0 {
		t.Errorf("scores %v %v %v", s0, s1, s2)
	}
	if up := bm.Upper(q); s0/up <= 0 || s0/up > 1 {
		t.Errorf("normalised score out of range: %v", s0/up)
	}
	if NewBM25(nil).Score(q, 0) != 0 {
		t.Error("empty corpus must score 0")
	}
}

func TestCosine(t *testing.T) {
	if c := Cosine([]float32{1, 0}, []float32{1, 0}); math.Abs(c-1) > 1e-9 {
		t.Errorf("same = %v", c)
	}
	if c := Cosine([]float32{1, 0}, []float32{0, 1}); math.Abs(c) > 1e-9 {
		t.Errorf("orthogonal = %v", c)
	}
	if c := Cosine([]float32{1, 1}, []float32{-1, -1}); math.Abs(c+1) > 1e-9 {
		t.Errorf("opposite = %v", c)
	}
	if Cosine([]float32{1}, []float32{1, 2}) != 0 || Cosine(nil, nil) != 0 || Cosine([]float32{0, 0}, []float32{1, 1}) != 0 {
		t.Error("degenerate inputs must give 0")
	}
}

func TestScoreMath(t *testing.T) {
	row := func(w, src, st string) model.RubricRow {
		return model.RubricRow{Weight: w, WeightSource: src, Status: st}
	}
	cases := []struct {
		name   string
		rows   []model.RubricRow
		score  int
		capped bool
	}{
		{"all met", []model.RubricRow{row("must", "stated", "met"), row("nice", "stated", "met")}, 100, false},
		// must(3) met + should(2) partial(0.5->1) + nice(1) unknown(0.3) = (3+1+0.3)/6
		{"mixed", []model.RubricRow{row("must", "stated", "met"), row("should", "stated", "partial"), row("nice", "stated", "unknown")}, 72, false},
		{"must missed is capped", []model.RubricRow{row("must", "stated", "not_met"), row("should", "stated", "met"), row("should", "stated", "met"), row("nice", "stated", "met")}, 60, true},
		{"missed estimated must counts as should and is not capped", []model.RubricRow{row("must", "estimated", "not_met"), row("should", "stated", "met"), row("nice", "stated", "met")}, 60, false},
		{"all unknown", []model.RubricRow{row("must", "stated", "unknown"), row("should", "stated", "unknown")}, 30, false},
		{"none met", []model.RubricRow{row("must", "stated", "not_met")}, 0, false},
		{"empty", nil, 0, false},
	}
	for _, c := range cases {
		s, capped := Score(c.rows)
		if s != c.score || capped != c.capped {
			t.Errorf("%s: score=%d capped=%v, want %d %v", c.name, s, capped, c.score, c.capped)
		}
	}
}

func TestBuildRowsDropsUnknownFactIDs(t *testing.T) {
	var r rubricResult
	_ = json.Unmarshal([]byte(`{"requirements":[
	 {"text":"Go","weight":"must","weight_source":"stated","status":"met","fact_ids":["skill.go","skill.invented"],"note":"x"},
	 {"text":"Rust","weight":"nice","weight_source":"stated","status":"met","fact_ids":["skill.rust"],"note":"y"},
	 {"text":"SQL","weight":"should","weight_source":"stated","status":"not_met","fact_ids":[],"note":"z"}],
	 "verdict_tr":"v","gaps":[]}`), &r)
	rows := buildRows(r, map[string]bool{"skill.go": true})
	if len(rows[0].FactIDs) != 1 || rows[0].FactIDs[0] != "skill.go" || rows[0].Status != "met" {
		t.Errorf("row0 = %+v", rows[0])
	}
	if rows[1].Status != "unknown" || len(rows[1].FactIDs) != 0 {
		t.Errorf("an unsupported 'met' must be downgraded: %+v", rows[1])
	}
	if rows[2].Status != "not_met" {
		t.Errorf("row2 = %+v", rows[2])
	}
}

// --- engine with a fake provider ---

type fakeProv struct {
	calls atomic.Int32
	mu    sync.Mutex
	users []string
	fn    func(user string) (string, error)
}

func (f *fakeProv) ID() string         { return "fake" }
func (f *fakeProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (f *fakeProv) NativeSchema() bool { return true }
func (f *fakeProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (f *fakeProv) Complete(_ context.Context, r llm.Request) (llm.Response, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.users = append(f.users, r.User)
	f.mu.Unlock()
	txt, err := f.fn(r.User)
	return llm.Response{Text: txt, Provider: "fake", Model: "fake-1"}, err
}

// answer builds a rubric reply that cites the facts present in the prompt.
func answer(user string) (string, error) {
	cite := `"skill.go"`
	if !strings.Contains(user, "[skill.go]") {
		cite = ""
	}
	status := "met"
	if cite == "" {
		status = "unknown"
	}
	return fmt.Sprintf(`{"requirements":[
	 {"text":"Go","weight":"must","weight_source":"stated","status":"%s","fact_ids":[%s],"note":"Go biliyor"},
	 {"text":"Kubernetes","weight":"nice","weight_source":"stated","status":"not_met","fact_ids":[],"note":"yok"}],
	 "verdict_tr":"Uygun görünüyor.","gaps":["Kubernetes"]}`, status, cite), nil
}

type env struct {
	st   *store.Store
	eng  *Engine
	prov *fakeProv
	prof *profile.Profile
	ids  []int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return newEnvOn(t, st, &fakeProv{fn: answer}, true)
}

// newEnvOn wires an engine onto st; seed inserts the sample jobs and provider
// (skipped when reopening an existing database).
func newEnvOn(t *testing.T, st *store.Store, prov *fakeProv, seed bool) *env {
	t.Helper()
	ctx := context.Background()
	var err error
	if seed {
		if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if seed {
		if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	e := &env{st: st, prov: prov, prof: ex(t)}
	e.eng = NewEngine(st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
	e.eng.Now = func() time.Time { return now }
	e.eng.Workers = 2

	mk := func(title, company, city string, et model.EmploymentType, desc string) model.Job {
		return model.Job{CanonicalKey: company + "|" + title, Source: model.ATSLever, SourceID: title, URL: "https://x/" + title,
			Title: title, Company: company, CompanySlug: company, City: city, Country: "TR", LocationText: city, Remote: model.RemoteOnsite,
			EmploymentType: et, RoleCategory: "software", DescriptionText: desc,
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: title, URL: "https://x/" + title}}}
	}
	jobs := []model.Job{
		mk("Backend Developer Intern", "Acme", "İstanbul", model.EmploymentInternship, "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."),
		mk("Go Engineer Intern", "Beta", "İstanbul", model.EmploymentInternship, "We build backend services in Go and PostgreSQL. Interns welcome, Docker is a plus."),
		mk("Marketing Intern", "Gamma", "İstanbul", model.EmploymentInternship, "Sosyal medya kampanyaları ve içerik üretimi için stajyer aranıyor."),
		mk("Senior Platform Engineer", "Delta", "İstanbul", model.EmploymentFullTime, "Senior engineer for our platform team with ten years of Go and Kubernetes."),
		mk("Intern in Ankara", "Eps", "Ankara", model.EmploymentInternship, "Go backend internship in Ankara, onsite."),
	}
	if !seed {
		e.ids, err = st.JobIDs(ctx, model.JobFilter{}, 100)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", jobs)
	if err != nil {
		t.Fatal(err)
	}
	e.ids = ids
	return e
}

func (e *env) job(t *testing.T, i int) model.Job {
	t.Helper()
	j, err := e.st.GetJob(context.Background(), e.ids[i])
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestEngineEndToEnd(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// Senior full-time job is out by employment type and seniority-free; Ankara is out by city.
	if err := e.st.SetUserField(ctx, e.ids[3], "seniority", "senior"); err != nil {
		t.Fatal(err)
	}
	res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids})
	if err != nil {
		t.Fatal(err)
	}
	if res.FilteredOut != 2 || res.Ranked != 3 || res.Method != "bm25" {
		t.Fatalf("result = %+v", res)
	}
	if got := e.prov.calls.Load(); got != 3 {
		t.Fatalf("llm calls = %d", got)
	}
	j := e.job(t, 0)
	// must met (3) + nice not_met (0) over weights 3+1 = 75.
	if j.MatchStatus != model.MatchRanked || j.MatchScore != 75 || j.MatchReasons == nil {
		t.Fatalf("job0 = %s %v", j.MatchStatus, j.MatchScore)
	}
	if len(j.MatchReasons.Rubric) != 2 || j.MatchReasons.Rubric[0].FactIDs[0] != "skill.go" || j.MatchReasons.Verdict == "" || j.MatchReasons.Method != "bm25" {
		t.Fatalf("reasons = %+v", j.MatchReasons)
	}
	if j.MatchStale {
		t.Fatal("fresh result must not be stale")
	}
	if ankara := e.job(t, 4); ankara.MatchStatus != model.MatchFilteredOut || failedFilters(ankara.MatchReasons.Filter) != "location" {
		t.Fatalf("ankara = %s %+v", ankara.MatchStatus, ankara.MatchReasons)
	}
	// The profile text sent to the model carries fact IDs and no contact details.
	if u := e.prov.users[0]; !strings.Contains(u, "[proj.webserv.b2]") || strings.Contains(u, "example.com") {
		t.Fatalf("prompt:\n%s", u)
	}

	// A second run over the same jobs and profile re-reads nothing and calls nothing.
	res2, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Skipped != 3 || e.prov.calls.Load() != 3 {
		t.Fatalf("second run = %+v calls=%d", res2, e.prov.calls.Load())
	}
}

func TestCacheInvalidationOnProfileChange(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	req := RunRequest{IDs: e.ids[:2]}
	if _, err := e.eng.Execute(ctx, req); err != nil {
		t.Fatal(err)
	}
	first := e.prov.calls.Load()
	if first != 2 {
		t.Fatalf("calls = %d", first)
	}
	// Forcing with an unchanged profile is served from the LLM cache: no provider call.
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:2], Force: true}); err != nil {
		t.Fatal(err)
	}
	if e.prov.calls.Load() != first {
		t.Fatalf("unchanged profile must hit the cache, calls = %d", e.prov.calls.Load())
	}
	// Change the profile: results become stale, and a re-run calls the model again.
	e.prof.Skills[0].Items[0].Level = "advanced"
	_ = e.st.SetSetting(ctx, store.SettingProfileVersion, profile.MatchVersion(e.prof))
	if j := e.job(t, 0); !j.MatchStale {
		t.Fatal("result must be stale after a profile change")
	}
	lst, err := e.st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	stale := 0
	for _, it := range lst.Items {
		if it.MatchStale {
			stale++
		}
	}
	if stale != 2 {
		t.Fatalf("stale in list = %d", stale)
	}
	if _, err := e.eng.Execute(ctx, req); err != nil {
		t.Fatal(err)
	}
	if e.prov.calls.Load() != first+2 {
		t.Fatalf("calls after profile change = %d", e.prov.calls.Load())
	}
	if j := e.job(t, 0); j.MatchStale {
		t.Fatal("re-matched result must be fresh")
	}
}

func TestTopNLimitAndSelected(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s := DefaultSettings()
	s.TopN = 1
	if err := SaveSettings(ctx, e.st, s); err != nil {
		t.Fatal(err)
	}
	res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3]})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ranked != 1 || res.Prefiltered != 2 {
		t.Fatalf("result = %+v", res)
	}
	// The marketing job has the lowest local score and stays prefiltered; ranked jobs sort first.
	lst, _ := e.st.ListJobs(ctx, model.JobFilter{Sort: "match"}, model.Page{Limit: 10})
	if lst.Items[0].MatchStatus != model.MatchRanked {
		t.Fatalf("sort=match must put ranked first: %+v", lst.Items[0])
	}
	// The user explicitly selects the marketing job: it is reranked despite top-N.
	before := e.prov.calls.Load()
	res, err = e.eng.Execute(ctx, RunRequest{IDs: []int64{e.ids[2]}, Selected: true})
	if err != nil || res.Ranked != 1 || e.prov.calls.Load() != before+1 {
		t.Fatalf("selected: %+v %v", res, err)
	}
	// A selected job that fails a hard filter is still ranked, flagged as forced.
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{e.ids[4]}, Selected: true}); err != nil {
		t.Fatal(err)
	}
	j := e.job(t, 4)
	if j.MatchStatus != model.MatchRanked || !j.MatchReasons.Forced || j.MatchReasons.Filter.Passed {
		t.Fatalf("forced job = %s %+v", j.MatchStatus, j.MatchReasons)
	}
	// MinScore keeps jobs at or above the score; one without a score counts
	// with its approximate fit.
	got, _ := e.st.ListJobs(ctx, model.JobFilter{MinScore: 60}, model.Page{Limit: 10})
	ranked := 0
	for _, it := range got.Items {
		switch {
		case it.MatchStatus == model.MatchRanked && it.MatchScore >= 60:
			ranked++
		case it.MatchStatus != model.MatchPrefiltered || it.MatchLocal < 60:
			t.Errorf("job below the minimum listed: %+v", it)
		}
	}
	if ranked != 3 || got.Total != 4 {
		t.Fatalf("min score: %d ranked of %d", ranked, got.Total)
	}
}

func TestRerankFailureKeepsPrefilter(t *testing.T) {
	e := newEnv(t)
	e.prov.fn = func(string) (string, error) { return "not json at all", nil }
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || res.Ranked != 0 {
		t.Fatalf("result = %+v", res)
	}
	if j := e.job(t, 0); j.MatchStatus != model.MatchPrefiltered {
		t.Fatalf("status = %s", j.MatchStatus)
	}
}

func TestNoProviderStillPrefilters(t *testing.T) {
	e := newEnv(t)
	e.eng.LLM = nil
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3]})
	if err != nil || !res.Local || res.Warning != "" || res.Failed != 0 || res.Prefiltered != 3 {
		t.Fatalf("result = %+v %v", res, err)
	}
}

func TestEmptyProfileRefused(t *testing.T) {
	e := newEnv(t)
	e.prof = profile.New()
	if _, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids}); err == nil {
		t.Fatal("empty profile must be refused")
	}
}

type fakeEmbedder struct{}

func (fakeEmbedder) Model() string { return "fake-emb" }
func (fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		// One dimension per topic word: go-ness and marketing-ness.
		v := []float32{0, 0}
		if strings.Contains(strings.ToLower(t), "go") {
			v[0] = 1
		}
		if strings.Contains(strings.ToLower(t), "sosyal") {
			v[1] = 1
		}
		if v[0] == 0 && v[1] == 0 {
			v[0] = 0.1
		}
		out[i] = v
	}
	return out, nil
}

func TestEmbeddingPrefilterAndCache(t *testing.T) {
	e := newEnv(t)
	var embedCalls int
	e.eng.Embedder = func(context.Context, EmbeddingConfig) (Embedder, error) { return countingEmb{&embedCalls}, nil }
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3]})
	if err != nil {
		t.Fatal(err)
	}
	if res.Method != "embedding" {
		t.Fatalf("method = %s", res.Method)
	}
	first := embedCalls
	if first == 0 {
		t.Fatal("embedder never called")
	}
	// Vectors are cached in SQLite: forcing a re-run embeds nothing new.
	if _, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3], Force: true}); err != nil {
		t.Fatal(err)
	}
	if embedCalls != first {
		t.Fatalf("embedding cache miss: %d -> %d", first, embedCalls)
	}
}

type countingEmb struct{ n *int }

func (countingEmb) Model() string { return "fake-emb" }
func (c countingEmb) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	*c.n += len(texts)
	return fakeEmbedder{}.Embed(ctx, texts)
}

func TestEmbeddingFailureFallsBackToBM25(t *testing.T) {
	e := newEnv(t)
	e.eng.Embedder = func(context.Context, EmbeddingConfig) (Embedder, error) { return nil, ErrNoEmbedder }
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:2]})
	if err != nil || res.Method != "bm25" {
		t.Fatalf("%+v %v", res, err)
	}
}

// A run interrupted by quitting the app (context cancelled mid-run, database
// closed) is finished by Resume after reopening the database, and no job is
// sent to the LLM twice.
func TestRerankResumesAfterRestart(t *testing.T) {
	path := t.TempDir() + "/v.db"
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, quit := context.WithCancel(context.Background())
	prov := &fakeProv{}
	prov.fn = func(user string) (string, error) {
		if prov.calls.Load() == 2 {
			quit() // "quit the app" while the second answer is in flight
		}
		return answer(user)
	}
	e := newEnvOn(t, st, prov, true)
	e.eng.Workers = 1
	var jobIDs []int64
	for _, id := range e.ids[:2] {
		jobIDs = append(jobIDs, id)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: jobIDs}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancel, got %v", err)
	}
	if pend, run, _, _, _ := st.QueueCounts(context.Background(), store.KindRerank); pend+run == 0 {
		t.Fatal("interrupted items must stay in the queue")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st2.Close() })
	prov.fn = answer
	e2 := newEnvOn(t, st2, prov, false)
	e2.eng.Workers = 1
	n, err := e2.eng.Resume(context.Background())
	if err != nil || n == 0 {
		t.Fatalf("resume = %d %v", n, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for e2.eng.Active() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// The first job finished before the quit; the answer of the second one
	// arrived during it and is taken from the cache.
	if got := prov.calls.Load(); got != 2 {
		t.Fatalf("llm calls = %d, want 2 (one per job)", got)
	}
	for _, id := range jobIDs {
		j, err := st2.GetJob(context.Background(), id)
		if err != nil || j.MatchStatus != model.MatchRanked {
			t.Fatalf("job %d status %q err %v", id, j.MatchStatus, err)
		}
	}
	if pend, run, _, _, _ := st2.QueueCounts(context.Background(), store.KindRerank); pend+run != 0 {
		t.Fatalf("queue not drained: %d/%d", pend, run)
	}
}

func TestScoreWithConfig(t *testing.T) {
	row := func(w, src, st string) model.RubricRow {
		return model.RubricRow{Weight: w, WeightSource: src, Status: st}
	}
	mixed := []model.RubricRow{row("must", "stated", "met"), row("should", "stated", "partial"), row("nice", "stated", "unknown")}
	if s, capped := Score(mixed); s != 72 || capped {
		t.Fatalf("Score must keep the default result: %d %v", s, capped)
	}
	if s, capped := ScoreWith(mixed, DefaultScoringConfig()); s != 72 || capped {
		t.Fatalf("ScoreWith(default) = %d %v", s, capped)
	}
	cappedRows := []model.RubricRow{row("must", "stated", "not_met"), row("should", "stated", "met"), row("should", "stated", "met"), row("nice", "stated", "met")}
	custom := ScoringConfig{Must: 1, Should: 1, Nice: 1, Met: 1, Partial: 0.25, Unknown: 0.1, NotMet: 0, Cap: 100}
	cases := []struct {
		name   string
		cfg    ScoringConfig
		rows   []model.RubricRow
		score  int
		capped bool
	}{
		{"custom status values", custom, mixed, 45, false},
		{"custom cap", ScoringConfig{Must: 3, Should: 2, Nice: 1, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 50}, cappedRows, 50, true},
		{"cap not reached", ScoringConfig{Must: 3, Should: 2, Nice: 1, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 80}, cappedRows, 63, false},
		{"cap zero", ScoringConfig{Must: 3, Should: 2, Nice: 1, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 0}, []model.RubricRow{row("must", "stated", "not_met"), row("nice", "stated", "met")}, 0, true},
		{"estimated must uses should weight", ScoringConfig{Must: 1, Should: 2, Nice: 1, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 60},
			[]model.RubricRow{row("must", "estimated", "met"), row("should", "stated", "not_met")}, 50, false},
		{"unknown weight skipped", ScoringConfig{Must: 3, Should: 2, Nice: 1, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 60},
			[]model.RubricRow{row("bogus", "stated", "met"), row("should", "stated", "met")}, 100, false},
		{"empty", DefaultScoringConfig(), nil, 0, false},
	}
	for _, c := range cases {
		s, capped := ScoreWith(c.rows, c.cfg)
		if s != c.score || capped != c.capped {
			t.Errorf("%s: score=%d capped=%v, want %d %v", c.name, s, capped, c.score, c.capped)
		}
	}
}

func TestScoringConfigValidate(t *testing.T) {
	if err := DefaultScoringConfig().Validate(); err != nil {
		t.Fatalf("default invalid: %v", err)
	}
	cap100 := DefaultScoringConfig()
	cap100.Cap = 100
	if err := cap100.Validate(); err != nil {
		t.Errorf("cap 100 must be valid: %v", err)
	}
	cases := []struct {
		name string
		edit func(*ScoringConfig)
	}{
		{"must zero", func(c *ScoringConfig) { c.Must = 0 }},
		{"must negative", func(c *ScoringConfig) { c.Must = -1 }},
		{"should zero", func(c *ScoringConfig) { c.Should = 0 }},
		{"nice zero", func(c *ScoringConfig) { c.Nice = 0 }},
		{"met above 1", func(c *ScoringConfig) { c.Met = 1.1 }},
		{"partial negative", func(c *ScoringConfig) { c.Partial = -0.1 }},
		{"unknown above 1", func(c *ScoringConfig) { c.Unknown = 2 }},
		{"notMet negative", func(c *ScoringConfig) { c.NotMet = -0.01 }},
		{"cap zero", func(c *ScoringConfig) { c.Cap = 0 }},
		{"cap negative", func(c *ScoringConfig) { c.Cap = -1 }},
		{"cap above 100", func(c *ScoringConfig) { c.Cap = 101 }},
	}
	for _, c := range cases {
		cfg := DefaultScoringConfig()
		c.edit(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: validation accepted %+v", c.name, cfg)
		}
	}
}

func TestSettingsScoringDefaultsAndRoundTrip(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	def := DefaultSettings()
	if got := LoadSettings(ctx, st); got.Scoring != def.Scoring {
		t.Fatalf("fresh scoring = %+v, want %+v", got.Scoring, def.Scoring)
	}
	custom := def
	custom.TopN = 25
	custom.Threshold = 55
	custom.Scoring = ScoringConfig{Must: 4, Should: 2.5, Nice: 1.5, Met: 1, Partial: 0.4, Unknown: 0.2, NotMet: 0.1, Cap: 50}
	if err := SaveSettings(ctx, st, custom); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(ctx, st)
	if got.Scoring != custom.Scoring || got.TopN != 25 || got.Threshold != 55 || got.RerankClass != llm.ClassBulk {
		t.Fatalf("roundtrip = %+v", got)
	}

	// Legacy settings without the scoring key load the defaults.
	if err := st.SetSetting(ctx, SettingKey, `{"topN":30,"threshold":65,"rerankClass":"bulk","embedding":{"mode":"auto"}}`); err != nil {
		t.Fatal(err)
	}
	got = LoadSettings(ctx, st)
	if got.TopN != 30 || got.Threshold != 65 || got.Scoring != DefaultScoringConfig() {
		t.Fatalf("legacy load = %+v", got)
	}

	// Invalid fields in a stored scoring object fall back to defaults while
	// valid custom values survive.
	if err := st.SetSetting(ctx, SettingKey, `{"topN":30,"threshold":65,"rerankClass":"bulk","embedding":{"mode":"auto"},"scoring":{"must":0,"should":4,"met":1.5,"partial":0.4,"cap":200}}`); err != nil {
		t.Fatal(err)
	}
	want := DefaultScoringConfig()
	want.Should = 4
	want.Partial = 0.4
	if got := LoadSettings(ctx, st); got.Scoring != want {
		t.Fatalf("sanitized scoring = %+v, want %+v", got.Scoring, want)
	}

	// A stored cap of 0 (writable before validation tightened) also falls back
	// to the default instead of zeroing every missed must-have.
	st.SetSetting(ctx, SettingKey, `{"topN":30,"threshold":65,"rerankClass":"bulk","embedding":{"mode":"auto"},"scoring":{"must":4,"should":4,"nice":1,"met":1,"partial":0.4,"unknown":0.3,"notMet":0,"cap":0}}`)
	got = LoadSettings(ctx, st)
	if got.Scoring.Cap != DefaultScoringConfig().Cap {
		t.Fatalf("cap 0 load = %d, want %d", got.Scoring.Cap, DefaultScoringConfig().Cap)
	}

	// SaveSettings rejects invalid scoring and leaves the stored settings alone.
	bad := def
	bad.Scoring.Must = 0
	if err := SaveSettings(ctx, st, bad); err == nil {
		t.Fatal("invalid scoring accepted")
	}
	if got := LoadSettings(ctx, st); got.Scoring.Cap != DefaultScoringConfig().Cap {
		t.Fatalf("rejected save mutated settings: %+v", got.Scoring)
	}
}

func TestRescoreRanked(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	rubric := []model.RubricRow{
		{Text: "Go", Weight: "must", WeightSource: "stated", Status: "not_met"},
		{Text: "Docker", Weight: "nice", WeightSource: "stated", Status: "met"},
	}
	before, _ := json.Marshal(rubric)
	reasons := model.MatchReasons{Method: "bm25", Rubric: rubric, Verdict: "v", Capped: false}
	if err := e.st.SaveMatch(ctx, e.ids[0], store.MatchRecord{Status: model.MatchRanked, Score: 83, Reasons: reasons,
		Profile: "p", Hash: "h", At: "2026-12-16T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	// Ranked without rubric rows: skipped.
	if err := e.st.SaveMatch(ctx, e.ids[1], store.MatchRecord{Status: model.MatchRanked, Score: 50,
		Reasons: model.MatchReasons{Method: "bm25"}, Profile: "p", Hash: "h", At: "2026-12-16T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	// Ranked with unparseable reasons: skipped.
	if _, err := e.st.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = 12, match_reasons = 'not-json' WHERE id = ?`, e.ids[2]); err != nil {
		t.Fatal(err)
	}
	// Non-ranked rows are not touched even when they have rubric rows.
	if err := e.st.SaveMatch(ctx, e.ids[3], store.MatchRecord{Status: model.MatchPrefiltered, Score: 11,
		Reasons: model.MatchReasons{Method: "bm25", Rubric: rubric}, Profile: "p", Hash: "h", At: "2026-12-16T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}

	cfg := ScoringConfig{Must: 1, Should: 1, Nice: 5, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 40}
	res, err := RescoreRanked(ctx, e.st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.Skipped != 2 || res.Failed != 0 {
		t.Fatalf("rescore = %+v", res)
	}
	j, err := e.st.GetJob(ctx, e.ids[0])
	if err != nil {
		t.Fatal(err)
	}
	// must not_met (weight 1) + nice met (weight 5) => 83 raw, capped at 40.
	if j.MatchScore != 40 || j.MatchReasons == nil || !j.MatchReasons.Capped {
		t.Fatalf("rescored job: score=%v reasons=%+v", j.MatchScore, j.MatchReasons)
	}
	after, _ := json.Marshal(j.MatchReasons.Rubric)
	if string(before) != string(after) {
		t.Errorf("rubric rows changed:\nbefore %s\nafter  %s", before, after)
	}
	// The skipped rows keep their stored values.
	skippedJob, _ := e.st.GetJob(ctx, e.ids[1])
	if skippedJob.MatchScore != 50 {
		t.Errorf("ranked row without rubric was modified: %v", skippedJob.MatchScore)
	}
	pre, _ := e.st.GetJob(ctx, e.ids[3])
	if pre.MatchScore != 11 || pre.MatchStatus != model.MatchPrefiltered {
		t.Errorf("unranked row was modified: %+v", pre)
	}
}

func TestExecuteUsesConfiguredScoring(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s := DefaultSettings()
	s.Scoring = ScoringConfig{Must: 1, Should: 1, Nice: 5, Met: 1, Partial: 0.5, Unknown: 0.3, NotMet: 0, Cap: 60}
	if err := SaveSettings(ctx, e.st, s); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:1], Selected: true}); err != nil {
		t.Fatal(err)
	}
	j := e.job(t, 0)
	// Fake answer: must met (weight 1) + nice not_met (weight 5) => 100/6 => 17.
	if j.MatchStatus != model.MatchRanked || j.MatchScore != 17 {
		t.Fatalf("job score = %v status %q, want 17 ranked", j.MatchScore, j.MatchStatus)
	}
}
