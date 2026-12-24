package insights

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func keys(cs []Canon) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return strings.Join(out, ",")
}

func TestNormalizerAliasesAndNoise(t *testing.T) {
	n := NewNormalizer()
	cases := []struct{ in, want string }{
		{"JS", "javascript"}, {"javascript", "javascript"}, {"Java Script", "javascript"},
		{"k8s", "kubernetes"}, {"Kubernetes", "kubernetes"},
		{"Postgres", "postgresql"}, {"Golang", "go"}, {"Go", "go"},
		{"node.js", "nodejs"}, {"NodeJS", "nodejs"}, {"Node", "nodejs"},
		{"C++", "c++"}, {"cpp", "c++"}, {"C", "c"}, // C and C++ stay different
		{"ML", "machinelearning"}, {"Makine Öğrenmesi", "machinelearning"},
		{"Python (3+ yıl deneyim)", "python"}, {"Strong Python knowledge", "python"}, {"Docker deneyimi", "docker"},
		{"CI/CD", "cicd"}, {"REST APIs", "rest"},
	}
	for _, c := range cases {
		got := n.Canon(c.in)
		if len(got) != 1 {
			t.Errorf("%q -> %v", c.in, got)
			continue
		}
		// Compare through the alias group: both sides must map to the same key.
		if want := n.Key(c.want); got[0].Key != want && got[0].Key != c.want {
			t.Errorf("%q -> %q, want %q", c.in, got[0].Key, c.want)
		}
	}
	if n.Key("C++") == n.Key("C") {
		t.Error("C and C++ must stay distinct")
	}
	if d := n.Canon("k8s")[0].Display; d != "Kubernetes" {
		t.Errorf("display = %q", d)
	}
}

func TestNormalizerSplitsLumpedSkills(t *testing.T) {
	n := NewNormalizer()
	if got := keys(n.Canon("Python, SQL; Git")); got != "python,sql,git" {
		t.Errorf("comma split: %s", got)
	}
	if got := keys(n.Canon("HTML/CSS")); got != "html,css" {
		t.Errorf("known slash split: %s", got)
	}
	if got := n.Canon("CI/CD"); len(got) != 1 || !got[0].Known {
		t.Errorf("CI/CD must stay one skill: %v", got)
	}
	if got := n.Canon("R&D"); len(got) != 1 {
		t.Errorf("unknown parts stay whole: %v", got)
	}
}

func TestProfileAliasesMergeWithBuiltins(t *testing.T) {
	p, err := profile.Parse(`
schema_version: 1
skills:
  - name: Araçlar
    items:
      - {name: Golang, aliases: [Go-lang, Go]}
      - {name: Postgres}
      - {name: Terraform, aliases: [Terra]}
projects:
  - id: proj.x
    name: X
    tech: [k8s]
`)
	if err != nil {
		t.Fatal(err)
	}
	n := NewNormalizer(ProfileGroups(p)...)
	have := ProfileSkills(p, n)
	for _, raw := range []string{"Go", "golang", "PostgreSQL", "Kubernetes", "Terra", "Terraform"} {
		if len(have[n.Key(raw)]) == 0 {
			t.Errorf("profile should cover %q (key %q); have=%v", raw, n.Key(raw), have)
		}
	}
	if n.Key("Go-lang") != n.Key("Go") {
		t.Error("a user alias must join the built-in Go group")
	}
	if len(have[n.Key("Docker")]) != 0 {
		t.Error("Docker is not in the profile")
	}
	if ids := have[n.Key("k8s")]; len(ids) != 1 || ids[0] != "proj.x" {
		t.Errorf("tech facts = %v", ids)
	}
}

func TestWeekBucketing(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) // Wednesday
	if got := WeekStart(now).Format("2006-01-02"); got != "2026-12-14" {
		t.Errorf("week start = %s", got)
	}
	sunday := time.Date(2026, 12, 13, 23, 59, 0, 0, time.UTC)
	if got := WeekStart(sunday).Format("2006-01-02"); got != "2026-12-07" {
		t.Errorf("sunday belongs to the previous week, got %s", got)
	}
	cases := []struct {
		at   time.Time
		want int
	}{
		{now, 11}, // this week = last bucket
		{time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), 11}, // Monday 00:00
		{sunday, 10},
		{now.AddDate(0, 0, -7*11), 0},  // oldest bucket
		{now.AddDate(0, 0, -7*12), -1}, // outside
		{now.AddDate(0, 0, 7), -1},     // future (next week)
		{time.Time{}, -1},
	}
	for _, c := range cases {
		if got := WeekIndex(c.at, now, 12); got != c.want {
			t.Errorf("WeekIndex(%v) = %d, want %d", c.at, got, c.want)
		}
	}
	// A DST-free check across a year boundary.
	jan := time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)
	if got := WeekIndex(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), jan, 12); got != 10 {
		t.Errorf("year boundary bucket = %d", got)
	}
}

func row(id int64, firstSeen string, req, nice []string) store.InsightRow {
	return store.InsightRow{ID: id, Title: fmt.Sprintf("Job %d", id), Company: "Acme", CompanySlug: "acme", FirstSeenAt: firstSeen,
		SkillsRequired: req, SkillsNice: nice, RoleCategory: "software", EmploymentType: "internship", City: "İstanbul", Remote: "onsite", Source: "lever", UserState: "new"}
}

func TestDemandAggregationTrendAndGaps(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	ts := func(daysAgo int) string { return model.FormatTime(now.AddDate(0, 0, -daysAgo)) }
	rows := []store.InsightRow{
		// previous four weeks: no Kubernetes
		row(1, ts(40), []string{"JS", "Python"}, nil),
		row(2, ts(35), []string{"javascript"}, []string{"Docker"}),
		// latest four weeks: Kubernetes appears
		row(3, ts(10), []string{"k8s", "Python"}, nil),
		row(4, ts(3), []string{"Kubernetes"}, []string{"Python"}),
		row(5, ts(1), []string{"Golang", "kubernetes, Docker"}, nil),
		row(6, ts(1), nil, nil), // no skills extracted: not counted
	}
	n := NewNormalizer()
	have := map[string][]string{n.Key("Python"): {"skill.python"}}
	rep := Demand(rows, n, have, now)
	if rep.Jobs != 6 || rep.WithSkills != 5 {
		t.Fatalf("jobs=%d withSkills=%d", rep.Jobs, rep.WithSkills)
	}
	by := map[string]SkillStat{}
	for _, s := range rep.Skills {
		by[s.Key] = s
	}
	k := by["kubernetes"]
	if k.Count != 3 || k.Required != 3 || k.InProfile {
		t.Errorf("kubernetes = %+v", k)
	}
	if k.Name != "Kubernetes" {
		t.Errorf("display = %q", k.Name)
	}
	if js := by["javascript"]; js.Count != 2 {
		t.Errorf("JS and javascript are one skill: %+v", js)
	}
	py := by["python"]
	if py.Count != 3 || py.Required != 2 || py.Nice != 1 || !py.InProfile || py.FactIDs[0] != "skill.python" {
		t.Errorf("python = %+v", py)
	}
	if d := by["docker"]; d.Count != 2 || d.Nice != 1 || d.Required != 1 {
		t.Errorf("docker = %+v", d)
	}
	// Weekly buckets: last bucket (this week) holds jobs 4 and 5 (3 and 1 days ago are Sat-Sun-Mon? check by count).
	var total int
	for _, c := range rep.WeekTotals {
		total += c
	}
	if total != 5 {
		t.Errorf("all five jobs fall inside the 12-week window, got %d", total)
	}
	if !k.TrendKnown || k.TrendPP <= 50 {
		t.Errorf("kubernetes trend should be strongly positive: %+v", k)
	}
	if by["javascript"].TrendPP >= 0 {
		t.Errorf("javascript trend should be negative: %+v", by["javascript"])
	}
	// Order: count desc.
	if rep.Skills[0].Count < rep.Skills[len(rep.Skills)-1].Count {
		t.Error("skills not sorted by count")
	}
	// Missing = demanded and not in the profile, most demanded first.
	if len(rep.Missing) == 0 || rep.Missing[0].Key != "kubernetes" {
		t.Errorf("missing = %+v", rep.Missing)
	}
	for _, m := range rep.Missing {
		if m.InProfile {
			t.Errorf("profile skill listed as missing: %s", m.Key)
		}
	}
}

func TestSelectJobsScopes(t *testing.T) {
	mk := func(id int64, mut func(*store.InsightRow)) store.InsightRow {
		r := row(id, "2026-12-10T00:00:00Z", []string{"Go"}, nil)
		mut(&r)
		return r
	}
	rows := []store.InsightRow{
		mk(1, func(r *store.InsightRow) {}),
		mk(2, func(r *store.InsightRow) { r.Closed = true }),
		mk(3, func(r *store.InsightRow) { r.UserState = "hidden" }),
		mk(4, func(r *store.InsightRow) { r.RoleCategory = "healthcare" }),
		mk(5, func(r *store.InsightRow) { r.EmploymentType = "full_time" }),
		mk(6, func(r *store.InsightRow) { r.City = "Berlin" }),
		mk(7, func(r *store.InsightRow) { r.City, r.Remote = "Berlin", "remote" }),
		mk(8, func(r *store.InsightRow) { r.City = "" }),
		mk(9, func(r *store.InsightRow) { r.MatchStatus, r.MatchScore = "ranked", 90 }),
		mk(10, func(r *store.InsightRow) { r.MatchStatus, r.MatchScore = "ranked", 70 }),
		mk(11, func(r *store.InsightRow) { r.MatchStatus, r.MatchScore = "ranked", 95; r.Closed = true }),
	}
	ids := func(rs []store.InsightRow) string {
		var s []string
		for _, r := range rs {
			s = append(s, fmt.Sprint(r.ID))
		}
		return strings.Join(s, ",")
	}
	prefs := &profile.Preferences{RoleCategories: []string{"software"}, EmploymentTypes: []string{"internship"}, Cities: []string{"istanbul"}}
	if got := ids(SelectJobs(rows, ScopePrefs, prefs, 0)); got != "1,8,9,10" {
		t.Errorf("prefs scope = %s (unknown city stays, remote Berlin needs remote_ok)", got)
	}
	prefs.RemoteOK = true
	if got := ids(SelectJobs(rows, ScopePrefs, prefs, 0)); got != "1,7,8,9,10" {
		t.Errorf("prefs scope with remote_ok = %s", got)
	}
	if got := ids(SelectJobs(rows, ScopeTop, prefs, 1)); got != "9" {
		t.Errorf("top-1 = %s", got)
	}
	if got := ids(SelectJobs(rows, ScopeTop, nil, 5)); got != "9,10" {
		t.Errorf("top = %s (closed jobs never count)", got)
	}
	if got := len(SelectJobs(rows, ScopeAll, nil, 0)); got != 8 {
		t.Errorf("all open = %d", got)
	}
}

func TestMarketCounts(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	mk := func(id int64, daysAgo int, mut func(*store.InsightRow)) store.InsightRow {
		r := row(id, model.FormatTime(now.AddDate(0, 0, -daysAgo)), nil, nil)
		if mut != nil {
			mut(&r)
		}
		return r
	}
	rows := []store.InsightRow{
		mk(1, 2, func(r *store.InsightRow) { r.DeadlineAt = "2026-12-20T20:59:59Z" }),
		mk(2, 20, func(r *store.InsightRow) { r.City, r.Remote, r.Source = "Ankara", "remote", "youthall" }),
		mk(3, 9, func(r *store.InsightRow) { r.DeadlineAt = "2026-12-01T00:00:00Z" }), // passed
		mk(4, 1, func(r *store.InsightRow) { r.Closed = true }),
		mk(5, 1, func(r *store.InsightRow) { r.UserState = "hidden" }),
		mk(6, 30, func(r *store.InsightRow) { r.DeadlineAt = "2027-02-01T00:00:00Z" }), // far away
	}
	m := Market(rows, now)
	if m.Open != 4 || m.NewThisWeek != 1 || m.ClosingSoon != 1 || len(m.Closing) != 1 || m.Closing[0].ID != 1 {
		t.Errorf("market = %+v", m)
	}
	if m.Closing[0].DaysLeft != 4 {
		t.Errorf("days left = %d", m.Closing[0].DaysLeft)
	}
	if m.BySource[0].Value != "lever" || m.BySource[0].Count != 3 || m.BySource[1].Value != "youthall" {
		t.Errorf("bySource = %+v", m.BySource)
	}
	var weekly int
	for _, c := range m.Weekly {
		weekly += c
	}
	if weekly != 4 {
		t.Errorf("weekly total = %d", weekly)
	}
}

// ---- plans -----------------------------------------------------------

type fakeRunner struct {
	answer string
	calls  int
}

func (f *fakeRunner) Run(_ context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	f.calls++
	raw := json.RawMessage(f.answer)
	if t.Validate != nil {
		if err := t.Validate(raw); err != nil {
			return llm.Response{}, err
		}
	}
	return llm.Response{JSON: raw, Provider: "fake", Model: "m"}, nil
}

const planJSON = `{"summary_tr":"Kubernetes temelleri.","weeks":[
 {"goal_tr":"Kavramlar","tasks_tr":["Pod ve Deployment oku","minikube kur"],"resources":[{"title":"Kubernetes docs","url":"https://kubernetes.io/docs/","kind":"docs"},{"title":"Bir kurs","url":"not a url","kind":"course"}]},
 {"goal_tr":"Uygulama","tasks_tr":["Bir Go servisini dağıt"],"resources":[]}],
 "project":{"title_tr":"Mini dağıtım","description_tr":"Servisi minikube'a dağıt.","deliverables_tr":["README","manifest dosyaları"],"fact_hint_tr":"Bir servisi Kubernetes'e dağıttım."}}`

func newEngine(t *testing.T, r Runner) *Engine {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	p := profile.New()
	return &Engine{Store: st, LLM: r, Profile: func() (*profile.Profile, error) { return p, nil }}
}

func TestPlanLifecycle(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answer: planJSON}
	e := newEngine(t, f)
	p, err := e.GeneratePlan(ctx, "k8s", 7, []string{"Intern @ Acme"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.SkillKey != "kubernetes" || p.Skill != "Kubernetes" || len(p.Weeks) != 2 || p.Total != 3 || p.Saved || !p.Suggestion {
		t.Fatalf("plan = %+v", p)
	}
	if p.Weeks[0].Resources[0].URL != "https://kubernetes.io/docs/" || p.Weeks[0].Resources[1].URL != "" {
		t.Errorf("resource URLs must be kept only when https: %+v", p.Weeks[0].Resources)
	}
	// A second call without force reads the stored plan.
	if _, err := e.GeneratePlan(ctx, "Kubernetes", 7, nil, false); err != nil || f.calls != 1 {
		t.Fatalf("cache: calls=%d err=%v", f.calls, err)
	}
	list, err := e.ListPlans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("unsaved suggestions are not listed: %v", list)
	}
	if _, err := e.SetSaved(ctx, "kubernetes", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SetTaskDone(ctx, "kubernetes", "w1t2", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SetTaskDone(ctx, "kubernetes", "w9t9", true); err == nil {
		t.Error("unknown task id must fail")
	}
	got, err := e.GetPlan(ctx, "kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Saved || len(got.Done) != 1 || got.Done[0] != "w1t2" {
		t.Fatalf("progress = %+v", got)
	}
	// Regenerating resets progress but keeps the plan saved.
	again, err := e.GeneratePlan(ctx, "kubernetes", 7, nil, true)
	if err != nil || !again.Saved || len(again.Done) != 0 || f.calls != 2 {
		t.Fatalf("regenerate: %+v err=%v calls=%d", again, err, f.calls)
	}
	list, err = e.ListPlans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Errorf("saved list = %v", list)
	}
	if _, err := e.SetSaved(ctx, "kubernetes", false); err != nil {
		t.Fatal(err)
	}
	p, err = e.GetPlan(ctx, "kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	if p != nil {
		t.Error("unsaving deletes the plan")
	}
}

func TestPlanValidation(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answer: `{"summary_tr":"x","weeks":[{"goal_tr":"a","tasks_tr":["b"],"resources":[]}],"project":{"title_tr":"p","description_tr":"d","deliverables_tr":[],"fact_hint_tr":""}}`}
	e := newEngine(t, f)
	if _, err := e.GeneratePlan(ctx, "Rust", 0, nil, false); err == nil {
		t.Fatal("a one-week plan must be rejected (2-6 weeks)")
	}
}

func TestReportUsesStoredExtraction(t *testing.T) {
	ctx := context.Background()
	e := newEngine(t, &fakeRunner{})
	j := model.Job{CanonicalKey: "acme|intern|ist", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Intern", Company: "Acme", CompanySlug: "acme",
		City: "İstanbul", EmploymentType: model.EmploymentInternship, Remote: model.RemoteOnsite, RoleCategory: "software",
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://x/1"}}}
	if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Store.DB().Exec(`UPDATE jobs SET skills_required = ?, skills_nice = ?`, `["JS","k8s"]`, `["Docker"]`); err != nil {
		t.Fatal(err)
	}
	rep, err := e.Report(ctx, ScopeAll, 0)
	if err != nil || rep.WithSkills != 1 || len(rep.Skills) != 3 || rep.HasProfile {
		t.Fatalf("report = %+v err=%v", rep, err)
	}
	mk, err := e.Market(ctx)
	if err != nil || mk.Open != 1 {
		t.Fatalf("market = %+v err=%v", mk, err)
	}
	card, err := Company(ctx, e.Store, "acme")
	if err != nil || card.Open != 1 || len(card.Jobs) != 1 || card.Name != "Acme" {
		t.Fatalf("card = %+v err=%v", card, err)
	}
	if err := e.Store.SetCompanyNotes(ctx, "acme", "Güzel ofis"); err != nil {
		t.Fatal(err)
	}
	e.Store.SetUserState(ctx, card.Jobs[0].ID, model.StateRejected)
	card, _ = Company(ctx, e.Store, "acme")
	if card.Notes != "Güzel ofis" || card.History.Rejected != 1 {
		t.Fatalf("card = %+v", card)
	}
}

func TestMatchesPrefsLegacyBusinessAndOther(t *testing.T) {
	p := profile.Preferences{RoleCategories: []string{"business"}}
	for role, want := range map[string]bool{"legal": true, "finance-accounting": true, "other": true, "": true, "software": false, "healthcare": false} {
		r := row(1, "2026-12-10T00:00:00Z", nil, nil)
		r.RoleCategory = role
		if got := matchesPrefs(r, p); got != want {
			t.Errorf("role %q: matchesPrefs = %v, want %v", role, got, want)
		}
	}
}
