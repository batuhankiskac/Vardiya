package apply

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func newEngine(t *testing.T, runner Runner) (*Engine, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	j := model.Job{CanonicalKey: "acme|intern|ist", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Software Engineering Intern", Company: "Acme Robotics",
		CompanySlug: "Acme Robotics", City: "İstanbul", Language: "en", EmploymentType: model.EmploymentInternship, Remote: model.RemoteOnsite,
		DescriptionText: "Acme Robotics builds warehouse robots. Work with Go and Kubernetes.", Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://x/1"}}}
	if _, err := st.ApplyFetch(ctx, "Acme Robotics", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	ids, _ := st.JobIDs(ctx, model.JobFilter{}, 5)
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Store: st, Profile: func() (*profile.Profile, error) { return p, nil }, LLM: runner, DataDir: t.TempDir()}, ids[0]
}

func okRunner() *fakeRunner {
	letter := "Dear Hiring Team,\\n\\nI am applying for the Software Engineering Intern role at Acme Robotics. " +
		strings.Repeat("At Atölye Yazılım I extended a Go REST service with pagination and filtering endpoints. ", 3) + "\\n\\nBest regards,\\nAyşe Örnek"
	return &fakeRunner{answers: map[string]string{
		"apply_select":   `{"fact_ids":["exp.atolye.b1","proj.webserv.b1"],"skills":["skill.go"],"rationale_tr":"Go ve REST vurgulandı."}`,
		"apply_rephrase": `{"bullets":[{"fact_id":"exp.atolye.b1","text":"Added pagination and filtering endpoints to a Go REST service, cutting latency by 40%."},{"fact_id":"proj.webserv.b1","text":"Wrote an HTTP/1.1 server in C++98."}]}`,
		"apply_entail":   `{"results":[{"id":"exp.atolye.b1","verdict":"unsupported","reason":"yüzde kaynakta yok"}]}`,
		"apply_letter":   `{"text":"` + letter + `","fact_ids":["exp.atolye.b1"]}`,
		"apply_answers":  `{"answers":[{"key":"why_company","text":"","fact_ids":[]},{"key":"why_role","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]},{"key":"relevant_experience","text":"I extended a Go REST service.","fact_ids":["exp.atolye.b1"]}]}`,
	}}
}

func TestEngineLifecycle(t *testing.T) {
	ctx := context.Background()
	r := okRunner()
	e, jobID := newEngine(t, r)
	e.Store.SetSetting(ctx, SettingEntailment, "1")

	if v, err := e.Get(ctx, jobID); err != nil || v != nil {
		t.Fatalf("no package yet: %v %v", v, err)
	}
	v, err := e.Generate(ctx, jobID, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Lang != "en" || len(v.BulletViews) != 2 || v.Status != StatusDraft {
		t.Fatalf("view: lang=%s bullets=%d status=%s", v.Lang, len(v.BulletViews), v.Status)
	}
	// The invented 40% must be flagged and the entailment verdict surfaced; neither silently dropped.
	b0 := v.BulletViews[0]
	got := kinds(b0.Flags)
	if !strings.Contains(got, "error:number:40%") || !strings.Contains(got, "entail") {
		t.Fatalf("flags = %s", got)
	}
	if v.FlagErrors < 2 {
		t.Fatalf("error count = %d", v.FlagErrors)
	}
	if strings.Join(r.calls, ",") != "apply_select,apply_rephrase,apply_entail,apply_letter,apply_answers" {
		t.Fatalf("call order: %v", r.calls)
	}
	// Generation moves the job to "preparing".
	if j, _ := e.Store.GetJob(ctx, jobID); j.UserState != model.StatePreparing {
		t.Fatalf("job state = %s", j.UserState)
	}
	// Answers: empty generated answer is left to the user.
	for _, a := range v.AnswerViews {
		if a.Key == QWhyCompany && (a.Text != "" || a.Source != SourceEmpty) {
			t.Fatalf("why_company: %+v", a)
		}
	}

	// User edits win and are re-validated.
	v, err = e.SaveCV(ctx, jobID, []BulletEdit{
		{FactID: "proj.webserv.b1", Text: "Built an HTTP/1.1 server in C++98."},
		{FactID: "exp.atolye.b1", Text: "Added pagination and filtering endpoints to a Go REST service."},
		{FactID: "ghost", Text: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if v.BulletViews[0].FactID != "proj.webserv.b1" || !v.BulletViews[0].Edited || len(v.BulletViews) != 2 {
		t.Fatalf("edit order/flags: %+v", v.BulletViews[0])
	}
	if hasErrors(v.BulletViews[1].Flags) {
		t.Fatalf("fixed bullet should no longer have errors: %v", kinds(v.BulletViews[1].Flags))
	}
	// Regenerating the letter must not touch the edited CV.
	if _, err := e.Regenerate(ctx, jobID, "letter", "my note", nil); err != nil {
		t.Fatal(err)
	}
	v, _ = e.Get(ctx, jobID)
	if v.BulletViews[0].Text != "Built an HTTP/1.1 server in C++98." {
		t.Fatalf("CV edits lost: %+v", v.BulletViews[0])
	}
	if !strings.Contains(r.users["apply_letter"], "my note") {
		t.Error("motivation note not passed to the letter prompt")
	}
	// Letter and answer edits.
	if v, err = e.SaveLetter(ctx, jobID, "Merhaba, kısa bir mektup."); err != nil || !v.Letter.Edited {
		t.Fatalf("letter: %+v %v", v, err)
	}
	if v, err = e.SaveAnswers(ctx, jobID, []AnswerEdit{{Key: QWhyCompany, Text: "Kendi cevabım"}}); err != nil {
		t.Fatal(err)
	}
	for _, a := range v.Answers {
		if a.Key == QWhyCompany && (a.Source != SourceUser || a.Text != "Kendi cevabım") {
			t.Fatalf("answer: %+v", a)
		}
	}
	// A new full generation keeps the status.
	if _, err := e.SetStatus(ctx, jobID, StatusReady); err != nil {
		t.Fatal(err)
	}
	if v, _ = e.Generate(ctx, jobID, "tr", "", nil); v.Status != StatusReady || v.Lang != "tr" {
		t.Fatalf("regenerate keeps status: %s %s", v.Status, v.Lang)
	}
	// "Başvuruldu" updates the job, undoing it returns to "preparing".
	if _, err := e.SetStatus(ctx, jobID, StatusApplied); err != nil {
		t.Fatal(err)
	}
	if j, _ := e.Store.GetJob(ctx, jobID); j.UserState != model.StateApplied {
		t.Fatalf("job state = %s", j.UserState)
	}
	if _, err := e.SetStatus(ctx, jobID, StatusReady); err != nil {
		t.Fatal(err)
	}
	if j, _ := e.Store.GetJob(ctx, jobID); j.UserState != model.StatePreparing {
		t.Fatalf("job state after undo = %s", j.UserState)
	}
	if _, err := e.SetStatus(ctx, jobID, "bogus"); err == nil {
		t.Fatal("invalid status accepted")
	}
}

func TestEngineRenderAndFiles(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, okRunner())
	if _, err := e.Binary(ctx); err != nil {
		t.Skip("typst not installed")
	}
	if _, err := e.Generate(ctx, jobID, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	prev, err := e.Preview(ctx, jobID)
	if err != nil || prev.Pages != 1 || len(prev.Images) != 1 || !strings.HasPrefix(prev.Images[0], "data:image/png;base64,") {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	folder, pdf, err := e.WriteFiles(ctx, jobID)
	if err != nil || !strings.HasSuffix(pdf, "-cv-en.pdf") || !strings.Contains(folder, "acme-robotics-software-engineering-intern") {
		t.Fatalf("files: %s %s %v", folder, pdf, err)
	}
	rep, err := e.CheckATS(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Checks {
		if !c.OK && c.Name != "Anahtar beceriler okunuyor" {
			t.Errorf("ATS check failed: %+v", c)
		}
	}
	// Typst missing: Turkish error with install hint.
	e.Store.SetSetting(ctx, model.SettingTypstPath, "/no/such/typst")
	if _, err := e.Preview(ctx, jobID); err == nil || !strings.Contains(err.Error(), "brew install typst") {
		t.Fatalf("missing typst error = %v", err)
	}
}

func TestProperFlagsSoftenWhenEntailmentSupports(t *testing.T) {
	p, lx := fixtureProfile(t)
	b := Bullet{FactID: "proj.webserv.b1", Text: "Wrote an HTTP/1.1 server in C++98 for the Capacitated Routing Problem.", Generated: "x"}
	if fl := BulletFlags(p, lx, b); !strings.Contains(kinds(fl), "error:proper:Capacitated") {
		t.Fatalf("without a model verdict the name flag is an error: %v", kinds(fl))
	}
	b.Entail = &Entailment{Hash: TextHash(b.Text), Verdict: "supported"}
	fl := BulletFlags(p, lx, b)
	if hasErrors(fl) || !strings.Contains(kinds(fl), "warn:proper:Capacitated") {
		t.Fatalf("supported verdict softens name flags to warnings: %v", kinds(fl))
	}
	// A technology the profile lacks stays an error whatever the model says.
	b.Text = "Wrote an HTTP/1.1 server in C++98 on Kubernetes."
	b.Entail = &Entailment{Hash: TextHash(b.Text), Verdict: "supported"}
	if fl := BulletFlags(p, lx, b); !hasErrors(fl) {
		t.Fatalf("invented technology must stay an error: %v", kinds(fl))
	}
}
