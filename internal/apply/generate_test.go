package apply

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// fakeRunner answers each task with canned JSON and records what it saw.
type fakeRunner struct {
	answers map[string]string
	calls   []string
	users   map[string]string
}

func (f *fakeRunner) Run(_ context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	f.calls = append(f.calls, t.Name)
	if f.users == nil {
		f.users = map[string]string{}
	}
	f.users[t.Name] = req.User
	raw := json.RawMessage(f.answers[t.Name])
	if t.Validate != nil {
		if err := t.Validate(raw); err != nil {
			return llm.Response{}, err
		}
	}
	return llm.Response{JSON: raw}, nil
}

func TestNormalizeSelectionValidatesIDs(t *testing.T) {
	p, _ := fixtureProfile(t)
	sel := NormalizeSelection(p,
		[]string{"exp.atolye.b2", "nope.b9", "edu.x", "exp.atolye", "exp.atolye.b2", "proj.webserv.b1", " "},
		[]string{"skill.go", "skill.nope", "exp.atolye.b1"})
	if strings.Join(sel.FactIDs, ",") != "exp.atolye.b2,proj.webserv.b1" {
		t.Fatalf("fact ids = %v", sel.FactIDs)
	}
	// "exp.atolye" is an item that has bullets: dropped, like unknown IDs.
	wantDropped := map[string]bool{"nope.b9": true, "edu.x": true, "exp.atolye": true, "skill.nope": true, "exp.atolye.b1": true}
	for _, d := range sel.Dropped {
		if !wantDropped[d] {
			t.Errorf("unexpected drop %q", d)
		}
		delete(wantDropped, d)
	}
	if len(wantDropped) != 0 {
		t.Errorf("not reported as dropped: %v", wantDropped)
	}
	for _, s := range sel.Skills {
		if !strings.HasPrefix(s, "skill.") {
			t.Errorf("non-skill id kept: %s", s)
		}
	}
}

func TestNormalizeSelectionCaps(t *testing.T) {
	p, _ := fixtureProfile(t)
	// Add many bullets to one item to exceed the per-item cap.
	for i := 0; i < 8; i++ {
		p.Projects[0].Bullets = append(p.Projects[0].Bullets, p.Projects[0].Bullets[0])
		p.Projects[0].Bullets[len(p.Projects[0].Bullets)-1].ID = "proj.webserv.b" + string(rune('2'+i))
	}
	var ids []string
	for _, b := range p.Projects[0].Bullets {
		ids = append(ids, b.ID)
	}
	sel := NormalizeSelection(p, ids, nil)
	if len(sel.FactIDs) != MaxBulletsPerItem {
		t.Fatalf("per-item cap: got %d", len(sel.FactIDs))
	}
}

func TestSelectRejectsAnswerWithoutValidIDs(t *testing.T) {
	p, _ := fixtureProfile(t)
	f := &fakeRunner{answers: map[string]string{"apply_select": `{"fact_ids":["made.up.b1"],"skills":[],"rationale_tr":"x"}`}}
	g := &Generator{LLM: f}
	if _, err := g.Select(context.Background(), p, modelJob("Go")); err == nil {
		t.Fatal("a selection with only invented IDs must be rejected (triggers the repair retry)")
	}
	f.answers["apply_select"] = `{"fact_ids":["exp.atolye.b1","made.up"],"skills":["skill.go"],"rationale_tr":"Go vurgulandı."}`
	sel, err := g.Select(context.Background(), p, modelJob("Go"))
	if err != nil || len(sel.FactIDs) != 1 || sel.FactIDs[0] != "exp.atolye.b1" || len(sel.Dropped) != 1 {
		t.Fatalf("sel=%+v err=%v", sel, err)
	}
}

func TestRephraseKeepsMasterTextWhenModelSkipsAFact(t *testing.T) {
	p, _ := fixtureProfile(t)
	f := &fakeRunner{answers: map[string]string{"apply_rephrase": `{"bullets":[{"fact_id":"exp.atolye.b1","text":"- Added pagination to a Go REST service."},{"fact_id":"exp.atolye.b2","text":"Ran CI tests."},{"fact_id":"ghost","text":"x"}]}`}}
	g := &Generator{LLM: f}
	sel := Selection{FactIDs: []string{"exp.atolye.b1", "exp.atolye.b2"}}
	bs, err := g.Rephrase(context.Background(), p, modelJob("Go"), "en", sel)
	if err != nil || len(bs) != 2 {
		t.Fatalf("bullets=%+v err=%v", bs, err)
	}
	if bs[0].Text != "Added pagination to a Go REST service." || bs[0].Generated != bs[0].Text {
		t.Fatalf("bullet 0 = %+v", bs[0])
	}
	if !strings.Contains(f.users["apply_rephrase"], "ALLOWED TERMS: Go, Golang") {
		t.Errorf("allowed terms (with aliases) missing from the prompt:\n%s", f.users["apply_rephrase"])
	}
	// A reply that omits a selected fact is rejected by the validator (repair retry).
	f.answers["apply_rephrase"] = `{"bullets":[{"fact_id":"exp.atolye.b1","text":"x"}]}`
	if _, err := g.Rephrase(context.Background(), p, modelJob("Go"), "en", sel); err == nil {
		t.Fatal("missing fact must fail validation")
	}
}

func TestLetterRulesAndFlags(t *testing.T) {
	p, _ := fixtureProfile(t)
	j := modelJob("Go")
	long := strings.Repeat("kelime ", 260)
	f := &fakeRunner{answers: map[string]string{"apply_letter": `{"text":"` + long + `","fact_ids":["exp.atolye.b1"]}`}}
	g := &Generator{LLM: f}
	bullets := []Bullet{{FactID: "exp.atolye.b1", Text: "Added pagination to a Go REST service."}}
	if _, err := g.Letter(context.Background(), p, j, "tr", bullets, Selection{}, ""); err == nil {
		t.Fatal("a letter over 250 words must be rejected")
	}
	cliche := "Dear Hiring Team,\\n\\nI am writing to express my interest in the internship. " + strings.Repeat("I extended a Go REST service. ", 8) + "\\n\\nBest regards,\\nAyşe"
	f.answers["apply_letter"] = `{"text":"` + cliche + `","fact_ids":["exp.atolye.b1"]}`
	if _, err := g.Letter(context.Background(), p, j, "en", bullets, Selection{}, ""); err == nil {
		t.Fatal("banned phrase must be rejected")
	}
	ok := "Dear Hiring Team,\\n\\nI am applying for the Software Engineering Intern role at Acme Robotics. " + strings.Repeat("At Atölye Yazılım I extended a Go REST service with pagination and filtering endpoints. ", 3) + "\\n\\nBest regards,\\nAyşe Örnek"
	f.answers["apply_letter"] = `{"text":"` + ok + `","fact_ids":["exp.atolye.b1","made.up"]}`
	l, err := g.Letter(context.Background(), p, j, "en", bullets, Selection{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.FactIDs) != 1 || l.FactIDs[0] != "exp.atolye.b1" {
		t.Fatalf("invalid cited ids must be dropped: %v", l.FactIDs)
	}
	if fl := LetterFlags(p, j, l); HasErrors(fl) {
		t.Fatalf("clean letter flagged: %v", kinds(fl))
	}
	l.Text += " I also shipped it on Kubernetes with a 30% speedup."
	fl := LetterFlags(p, j, l)
	got := kinds(fl)
	if !strings.Contains(got, "Kubernetes") || !strings.Contains(got, "30%") {
		t.Fatalf("invented tech/number must be flagged: %s", got)
	}
}

func TestAnswersUseBankFirst(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Answers = append(p.Answers, profileAnswer("ans.1", "Neden bu şirketi seçtin?", "Ürünlerinizi kullanıyorum."), profileAnswer("ans.2", "Maaş beklentiniz nedir?", "Asgari ücret"))
	p.Preferences.EarliestStart = "2026-06"
	p.Preferences.InternshipMonthsMin, p.Preferences.InternshipMonthsMax = 2, 3
	p.Preferences.CareerStage = profile.StageStudent // internship length is a student-only sentence
	f := &fakeRunner{answers: map[string]string{"apply_answers": `{"answers":[{"key":"why_role","text":"I extended a Go REST service, which fits this role.","fact_ids":["exp.atolye.b1"]},{"key":"relevant_experience","text":"","fact_ids":[]}]}`}}
	g := &Generator{LLM: f, Now: func() time.Time { return time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC) }}
	bullets := []Bullet{{FactID: "exp.atolye.b1", Text: "Added pagination to a Go REST service."}}
	as, err := g.Answers(context.Background(), p, modelJob("Go"), "en", bullets, Selection{})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]AnswerItem{}
	for _, a := range as {
		by[a.Key] = a
	}
	if a := by[QWhyCompany]; a.Source != SourceBank || a.Text != "Ürünlerinizi kullanıyorum." || a.BankID != "ans.1" {
		t.Errorf("why_company must come from the bank: %+v", a)
	}
	if a := by[QSalary]; a.Source != SourceBank || a.Text != "Asgari ücret" {
		t.Errorf("salary bank answer: %+v", a)
	}
	if a := by[QAvailability]; a.Source != SourceProfile || !strings.Contains(a.Text, "June 2026") || !strings.Contains(a.Text, "2-3 months") {
		t.Errorf("availability from preferences: %+v", a)
	}
	if a := by[QWhyRole]; a.Source != SourceGenerated || len(a.FactIDs) != 1 {
		t.Errorf("why_role generated: %+v", a)
	}
	if a := by[QExperience]; a.Source != SourceEmpty || a.Note == "" {
		t.Errorf("empty generated answer must be left to the user: %+v", a)
	}
	if strings.Contains(f.users["apply_answers"], "why_company") {
		t.Error("bank-answered questions must not be sent to the model")
	}
	// Without bank entry salary stays empty for the user.
	p.Answers = nil
	as, _ = g.Answers(context.Background(), p, modelJob("Go"), "en", bullets, Selection{})
	for _, a := range as {
		if a.Key == QSalary && (a.Text != "" || a.Source != SourceEmpty) {
			t.Errorf("salary must be left empty: %+v", a)
		}
	}
}

func TestEntailStoresVerdictByHash(t *testing.T) {
	p, _ := fixtureProfile(t)
	f := &fakeRunner{answers: map[string]string{"apply_entail": `{"results":[{"id":"exp.atolye.b1","verdict":"partial","reason":"ölçek kaynakta yok"}]}`}}
	g := &Generator{LLM: f, Entailment: true}
	// b2 carries its master text verbatim (fixture in validate_test.go), so
	// Entail must skip it; b1 is an edit and must be judged.
	bs := []Bullet{{FactID: "exp.atolye.b1", Text: "Added pagination to a large Go REST service.", Generated: "x"}, {FactID: "exp.atolye.b2", Text: "İki kişilik ekipte testleri CI hattında çalıştırdı ve süreyi 12 dakikadan 8 dakikaya indirdi."}}
	if err := g.Entail(context.Background(), p, bs); err != nil {
		t.Fatal(err)
	}
	if bs[0].Entail == nil || bs[0].Entail.Verdict != "partial" || bs[1].Entail != nil {
		t.Fatalf("entail: %+v / %+v", bs[0].Entail, bs[1].Entail)
	}
	if strings.Contains(f.users["apply_entail"], "exp.atolye.b2") {
		t.Errorf("a bullet identical to its master text must not be sent to entailment:\n%s", f.users["apply_entail"])
	}
	lx := NewLexicon(p)
	if fl := BulletFlags(p, lx, bs[0]); !strings.Contains(kinds(fl), "entail") {
		t.Fatalf("partial verdict must surface as a flag: %v", kinds(fl))
	}
	bs[0].Text += " daily" // an edit makes the verdict stale
	if fl := BulletFlags(p, lx, bs[0]); strings.Contains(kinds(fl), "entail") {
		t.Fatalf("stale verdict must not be shown: %v", kinds(fl))
	}
}

func TestBuildCVTemplateJSON(t *testing.T) {
	p, _ := fixtureProfile(t)
	app := Application{Lang: "en", Selection: Selection{FactIDs: []string{"exp.atolye.b1"}, Skills: []string{}},
		Bullets: []Bullet{{FactID: "exp.atolye.b1", Text: "Added pagination."}}}
	cv := BuildCV(p, app)
	raw, err := json.Marshal(cv)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"lang", "fontSize", "name", "contact", "sections"} {
		if _, ok := back[k]; !ok {
			t.Errorf("template JSON lacks %q", k)
		}
	}
	secs := back["sections"].([]any)
	first := secs[0].(map[string]any)
	if first["heading"] != "Experience" {
		t.Errorf("heading = %v (education is absent in the fixture, experience comes first)", first["heading"])
	}
	e := first["entries"].([]any)[0].(map[string]any)
	if e["dates"] != "07/2025 – 08/2025" || e["title"] != "Yaz Stajyeri" {
		t.Errorf("entry = %v", e)
	}
	if bl := e["bullets"].([]any); len(bl) != 1 || bl[0] != "Added pagination." {
		t.Errorf("bullets = %v", bl)
	}
	// Turkish build uses Turkish headings and the "Devam ediyor" label.
	app.Lang = "tr"
	p.Education = nil
	cvTR := BuildCV(p, app)
	if cvTR.Sections[0].Heading != "Deneyim" {
		t.Errorf("tr heading = %q", cvTR.Sections[0].Heading)
	}
	if got := dateSpan("2024-09", "", "tr"); got != "09/2024 – Devam ediyor" {
		t.Errorf("dateSpan = %q", got)
	}
}

var _ = model.Job{}

func TestSupersededBulletIsNotSelectedOrRendered(t *testing.T) {
	p, _ := fixtureProfile(t)
	e := &p.Experience[0]
	old := e.Bullets[0].ID
	e.Bullets = append(e.Bullets, profile.Bullet{Text: "Stronger replacement bullet.", Supersedes: old})
	profile.Normalize(p)
	nb := p.Experience[0].Bullets[len(p.Experience[0].Bullets)-1].ID

	idx, order := FactIndex(p)
	if idx[old].SupersededBy != nb {
		t.Fatalf("SupersededBy = %q, want %q", idx[old].SupersededBy, nb)
	}
	for _, id := range order {
		if id == old {
			t.Fatal("superseded bullet must not be offered")
		}
	}
	sel := NormalizeSelection(p, []string{old, nb}, nil)
	if len(sel.FactIDs) != 1 || sel.FactIDs[0] != nb {
		t.Fatalf("selection = %+v", sel)
	}
	// A stored package that still holds both versions renders only the new one.
	app := Application{Lang: "en", Selection: Selection{FactIDs: []string{old, nb}, Skills: []string{}},
		Bullets: []Bullet{{FactID: old, Text: "OLDTEXT"}, {FactID: nb, Text: "NEWTEXT"}}}
	txt := CVText(BuildCV(p, app))
	if strings.Contains(txt, "OLDTEXT") || !strings.Contains(txt, "NEWTEXT") {
		t.Fatalf("cv text:\n%s", txt)
	}
	// With only the old one stored, it still renders (nothing replaces it there).
	app.Bullets = app.Bullets[:1]
	if !strings.Contains(CVText(BuildCV(p, app)), "OLDTEXT") {
		t.Fatal("old bullet alone must still render")
	}
}
