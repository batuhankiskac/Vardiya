package interview

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

const testProfile = `
schema_version: 1
basics: {name: Ayşe Örnek, email: ayse@example.com}
experience:
  - id: exp.atolye
    company: Atölye Yazılım
    role: Yaz Stajyeri
    start: "2025-07"
    end: "2025-08"
    bullets:
      - id: exp.atolye.b1
        text: Go ile yazılmış REST servisine sayfalama ve filtreleme uç noktaları ekledi.
        tech: [Go, REST]
      - id: exp.atolye.b2
        text: İki kişilik ekipte testleri CI hattında çalıştırdı ve süreyi 12 dakikadan 8 dakikaya indirdi.
projects:
  - id: proj.webserv
    name: WebServ
    tech: [C++]
    bullets:
      - id: proj.webserv.b1
        text: C++98 ile HTTP/1.1 sunucusu yazdı.
skills:
  - name: Araçlar
    items:
      - {name: Go}
`

// fakeRunner answers by task name and applies the task validator like llm.Manager does.
type fakeRunner struct {
	answers map[string]string
	calls   map[string]int
	users   map[string]string
	systems map[string]string
}

func (f *fakeRunner) Run(_ context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	if f.calls == nil {
		f.calls, f.users, f.systems = map[string]int{}, map[string]string{}, map[string]string{}
	}
	f.calls[t.Name]++
	f.users[t.Name] = req.User
	f.systems[t.Name] = req.System
	raw := json.RawMessage(f.answers[t.Name])
	if t.Validate != nil {
		if err := t.Validate(raw); err != nil {
			return llm.Response{}, err
		}
	}
	return llm.Response{JSON: raw, Provider: "fake", Model: "m"}, nil
}

func newEngine(t *testing.T, f *fakeRunner) (*Engine, int64, *profile.Profile) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	j := model.Job{CanonicalKey: "acme|intern|ist", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Software Engineering Intern", Company: "Acme Robotics",
		CompanySlug: "acme", City: "İstanbul", Language: "en", EmploymentType: model.EmploymentInternship, Remote: model.RemoteOnsite,
		DescriptionText: "Work with Go and Kubernetes.", SkillsRequired: []string{"Go"}, Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://x/1"}}}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	ids, _ := st.JobIDs(ctx, model.JobFilter{}, 5)
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Store: st, LLM: f, Profile: func() (*profile.Profile, error) { return p, nil }}, ids[0], p
}

// reply builds a model reply of 4 filler company questions plus the given ones.
func reply(extra ...string) string {
	return replyAsk(`["Ekip yapısı nasıl?"]`, extra...)
}

func replyAsk(askJSON string, extra ...string) string {
	var qs []string
	filler := `{"kind":"company","text":"Neden biz?","why_tr":"motivasyon","skill":"","fact_ids":[],"star":{"situation_tr":"","task_tr":"","action_tr":"","result_tr":""},"prepare_tr":"Şirketi araştır."}`
	for range 4 {
		qs = append(qs, filler)
	}
	qs = append(qs, extra...)
	return `{"questions":[` + strings.Join(qs, ",") + `],"ask":` + askJSON + `}`
}

const goodQ = `{"kind":"technical","text":"REST servisinde sayfalamayı nasıl yaptın?","why_tr":"Go yeteneği","skill":"Go","fact_ids":["exp.atolye.b1"],
 "star":{"situation_tr":"Stajda bir Go REST servisi vardı.","task_tr":"Listeleme uç noktalarına sayfalama gerekiyordu.","action_tr":"Sayfalama ve filtreleme uç noktalarını ekledim.","result_tr":"Sonucu kendi sözlerinle anlat."},"prepare_tr":""}`

func TestGenerateGroundsAnswersOnProfileFacts(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}}
	e, jobID, _ := newEngine(t, f)
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(prep.Questions) != 5 || prep.Stale || prep.GeneratedBy != "fake m" || prep.Language != "en" {
		t.Fatalf("prep = %+v", prep)
	}
	var tech, company *Question
	for i := range prep.Questions {
		switch prep.Questions[i].Kind {
		case KindTechnical:
			tech = &prep.Questions[i]
		case KindCompany:
			company = &prep.Questions[i]
		}
	}
	if !tech.Grounded || tech.STAR == nil || tech.STAR.Action == "" || tech.FactIDs[0] != "exp.atolye.b1" {
		t.Errorf("technical = %+v", tech)
	}
	if prep.Facts["exp.atolye.b1"] == "" || strings.Contains(prep.Facts["exp.atolye.b1"], "silinmiş") {
		t.Errorf("cited fact text missing: %v", prep.Facts)
	}
	if company.Grounded || company.STAR != nil || company.Prepare == "" {
		t.Errorf("a question without facts has no outline but a preparation hint: %+v", company)
	}
	if !strings.Contains(f.users["interview_questions"], "[exp.atolye.b1]") || !strings.Contains(f.users["interview_questions"], "Software Engineering Intern") {
		t.Errorf("prompt lacks the profile facts or the job:\n%s", f.users["interview_questions"])
	}
	// A second Generate without force reads the stored prep.
	if _, err := e.Generate(ctx, jobID, false, ""); err != nil || f.calls["interview_questions"] != 1 {
		t.Fatalf("calls = %d err=%v", f.calls["interview_questions"], err)
	}
}

func TestUnknownFactIDsAreRejected(t *testing.T) {
	ctx := context.Background()
	bad := strings.Replace(goodQ, `"exp.atolye.b1"`, `"exp.madeup.b7"`, 1)
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(bad)}}
	e, jobID, _ := newEngine(t, f)
	_, err := e.Generate(ctx, jobID, false, "")
	if err == nil || !strings.Contains(err.Error(), "unknown fact ID") {
		t.Fatalf("a reply citing an unknown fact ID must be rejected, got %v", err)
	}
	if p, _ := e.Get(ctx, jobID); p != nil {
		t.Error("nothing may be stored after a rejected reply")
	}
}

func TestNumbersBeyondCitedFactsAreRejected(t *testing.T) {
	ctx := context.Background()
	invented := strings.Replace(goodQ, "Sayfalama ve filtreleme uç noktalarını ekledim.", "Gecikmeyi %40 azalttım.", 1)
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(invented)}}
	e, jobID, _ := newEngine(t, f)
	if _, err := e.Generate(ctx, jobID, false, ""); err == nil || !strings.Contains(err.Error(), "40") {
		t.Fatalf("an invented number must be rejected, got %v", err)
	}
	// A number the cited facts do state is fine.
	ok := strings.Replace(goodQ, `"fact_ids":["exp.atolye.b1"]`, `"fact_ids":["exp.atolye.b2"]`, 1)
	ok = strings.Replace(ok, "Sayfalama ve filtreleme uç noktalarını ekledim.", "CI süresini 12 dakikadan 8 dakikaya indirdim.", 1)
	f.answers["interview_questions"] = reply(ok)
	if _, err := e.Generate(ctx, jobID, false, ""); err != nil {
		t.Fatalf("numbers stated by the cited fact must pass: %v", err)
	}
}

func TestOutlineWithoutFactsIsDropped(t *testing.T) {
	ctx := context.Background()
	// The model wrote a STAR story but cites no fact: code removes it.
	fabricated := `{"kind":"behavioral","text":"Bir çatışmayı anlat.","why_tr":"ekip","skill":"","fact_ids":[],
	 "star":{"situation_tr":"Büyük bir ekipte liderdim.","task_tr":"t","action_tr":"a","result_tr":"r"},"prepare_tr":""}`
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(fabricated)}}
	e, jobID, _ := newEngine(t, f)
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	q := prep.Questions[len(prep.Questions)-1]
	if q.Kind != KindBehavioral || q.Grounded || q.STAR != nil || q.Prepare != wantDefaultPrepEN {
		t.Errorf("ungrounded outline must be dropped with English fallback: %+v", q)
	}
}

const wantDefaultPrepEN = defaultPrepEN

func TestUngroundedPrepareFallbackFollowsLanguage(t *testing.T) {
	ctx := context.Background()
	noPrepare := `{"kind":"behavioral","text":"Tell me about a conflict.","why":"teamwork","skill":"","fact_ids":[],"star":{"situation":"","task":"","action":"","result":""},"prepare":""}`
	cases := []struct {
		name string
		lang string
		want string
	}{
		{"english", "en", wantDefaultPrepEN},
		{"turkish", "tr", defaultPrepTR},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeRunner{answers: map[string]string{"interview_questions": reply(noPrepare)}}
			e, jobID, _ := newEngine(t, f)
			prep, err := e.Generate(ctx, jobID, false, c.lang)
			if err != nil {
				t.Fatal(err)
			}
			q := prep.Questions[len(prep.Questions)-1]
			if q.Grounded || q.STAR != nil || q.Prepare != c.want {
				t.Errorf("fallback prepare = %q, want %q (q=%+v)", q.Prepare, c.want, q)
			}
		})
	}
	// A Turkish posting with no explicit language also keeps the Turkish fallback.
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(noPrepare)}}
	e, jobID, _ := newEngine(t, f)
	if _, err := e.Store.DB().Exec(`UPDATE jobs SET language = 'tr' WHERE id = ?`, jobID); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if q := prep.Questions[len(prep.Questions)-1]; q.Prepare != defaultPrepTR {
		t.Errorf("Turkish posting fallback = %q, want %q", q.Prepare, defaultPrepTR)
	}
}

func TestPersistencePracticeAndFeedback(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{
		"interview_questions": reply(goodQ),
		"interview_feedback":  `{"summary_tr":"İyi başlangıç.","strengths_tr":["Somut"],"improve_tr":["Sonucu ekle"],"unsupported_tr":[]}`,
	}}
	e, jobID, _ := newEngine(t, f)
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	qid := prep.Questions[len(prep.Questions)-1].ID
	if _, err := e.Feedback(ctx, jobID, qid); err == nil {
		t.Error("feedback without an answer must fail")
	}
	if _, err := e.SaveAnswer(ctx, jobID, qid, "Sayfalama ekledim ve gecikmeyi 40 kat düşürdüm."); err != nil {
		t.Fatal(err)
	}
	out, err := e.Feedback(ctx, jobID, qid)
	if err != nil {
		t.Fatal(err)
	}
	fb := out.Questions[len(out.Questions)-1].Feedback
	if fb == nil || fb.Summary != "İyi başlangıç." || len(fb.Unsupported) != 1 || !strings.Contains(fb.Unsupported[0], "40") {
		t.Fatalf("a number that is not in the profile must be flagged by code: %+v", fb)
	}

	// "Restart": a fresh engine over the same store sees everything.
	e2 := &Engine{Store: e.Store, LLM: f, Profile: e.Profile}
	again, err := e2.Get(ctx, jobID)
	if err != nil || again == nil {
		t.Fatalf("get: %v %v", again, err)
	}
	last := again.Questions[len(again.Questions)-1]
	if last.Answer == "" || last.AnsweredAt == "" || last.Feedback == nil {
		t.Fatalf("practice state lost: %+v", last)
	}
	// Editing the answer invalidates the feedback; unknown questions fail.
	out, _ = e2.SaveAnswer(ctx, jobID, qid, "Yeni cevap")
	if out.Questions[len(out.Questions)-1].Feedback != nil {
		t.Error("feedback of an old answer must be dropped")
	}
	if _, err := e2.SaveAnswer(ctx, jobID, "q99", "x"); err == nil {
		t.Error("unknown question id must fail")
	}
	// Profile change marks the prep stale.
	p2, _ := profile.Parse(testProfile + "languages:\n  - {language: English, level: B2}\n")
	e3 := &Engine{Store: e.Store, LLM: f, Profile: func() (*profile.Profile, error) { return p2, nil }}
	if st, _ := e3.Get(ctx, jobID); !st.Stale {
		t.Error("changed profile => stale")
	}
	if err := e3.Delete(ctx, jobID); err != nil {
		t.Fatal(err)
	}
	if p, _ := e3.Get(ctx, jobID); p != nil {
		t.Error("deleted")
	}
}

func TestEmptyProfileIsRefused(t *testing.T) {
	f := &fakeRunner{}
	e, jobID, _ := newEngine(t, f)
	e.Profile = func() (*profile.Profile, error) { return profile.New(), nil }
	if _, err := e.Generate(context.Background(), jobID, false, ""); err == nil || f.calls["interview_questions"] != 0 {
		t.Fatalf("no profile => no model call, got err=%v calls=%v", err, f.calls)
	}
}

func TestGenerateCompanyContextLanguageAndAsk(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{"interview_questions": replyAsk(
		`["Ekip yapısı nasıl?","Ofisteki 40 kişilik ekip nasıl çalışıyor?"]`, goodQ)}}
	e, jobID, _ := newEngine(t, f)
	if err := e.Store.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme Robotics", Website: "https://acme.example",
		ATS: model.ATSLever, Board: "acme"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.Store.SetCompanyNotes(ctx, store.EmployerSlug("Acme Robotics"), "Ofiste 40 kişilik ekip; ürün odaklı."); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Generate(ctx, jobID, false, "tr")
	if err != nil {
		t.Fatal(err)
	}
	prompt := f.users["interview_questions"]
	for _, want := range []string{"Acme Robotics", "https://acme.example", "Ofiste 40 kişilik ekip; ürün odaklı.", "Output language: Turkish (tr)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if prep.Language != "tr" || len(prep.Ask) != 2 || prep.Ask[0] != "Ekip yapısı nasıl?" {
		t.Fatalf("prep = %+v", prep)
	}
	// The company notes and the ask questions survive a reload.
	again, err := e.Get(ctx, jobID)
	if err != nil || again == nil || again.Language != "tr" || len(again.Ask) != 2 {
		t.Fatalf("reloaded = %+v err=%v", again, err)
	}
}

func TestLanguageSelectionAndHeuristic(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		lang string
		want string
	}{
		{"explicit en", "en", "en"},
		{"explicit tr", "tr", "tr"},
		{"posting heuristic en", "", "en"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}}
			e, jobID, _ := newEngine(t, f)
			prep, err := e.Generate(ctx, jobID, false, c.lang)
			if err != nil {
				t.Fatal(err)
			}
			if prep.Language != c.want {
				t.Errorf("language = %q, want %q", prep.Language, c.want)
			}
			name := "English"
			if c.want == "tr" {
				name = "Turkish"
			}
			if phrase := "Output language: " + name + " (" + c.want + ")"; !strings.Contains(f.users["interview_questions"], phrase) {
				t.Errorf("prompt missing %q:\n%s", phrase, f.users["interview_questions"])
			}
		})
	}
	// Turkish posting defaults to Turkish when no language is requested.
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}}
	e, jobID, _ := newEngine(t, f)
	if _, err := e.Store.DB().Exec(`UPDATE jobs SET language = 'tr' WHERE id = ?`, jobID); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil || prep.Language != "tr" {
		t.Fatalf("turkish posting heuristic: prep=%+v err=%v", prep, err)
	}
	// Invalid language is rejected before any model call.
	bad := &fakeRunner{}
	eb, badJob, _ := newEngine(t, bad)
	if _, err := eb.Generate(ctx, badJob, false, "de"); err == nil || !strings.Contains(err.Error(), "desteklenmeyen dil") {
		t.Fatalf("invalid language error = %v", err)
	}
	if bad.calls["interview_questions"] != 0 {
		t.Errorf("invalid language must not call the model")
	}
}

func TestAskQuestionsAreSanitizedAndBounded(t *testing.T) {
	ctx := context.Background()
	items := []string{"  Ekip   yapısı nasıl? ", "", "Ekip yapısı nasıl?", strings.Repeat("Uzun ", 100)}
	for i := range 12 {
		items = append(items, "Soru "+string(rune('A'+i))+"?")
	}
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRunner{answers: map[string]string{"interview_questions": replyAsk(string(b), goodQ)}}
	e, jobID, _ := newEngine(t, f)
	prep, err := e.Generate(ctx, jobID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(prep.Ask) != maxAsk {
		t.Fatalf("ask len = %d, want %d: %v", len(prep.Ask), maxAsk, prep.Ask)
	}
	if prep.Ask[0] != "Ekip yapısı nasıl?" {
		t.Errorf("first ask = %q", prep.Ask[0])
	}
	if n := len([]rune(prep.Ask[2])); n > maxAskChars {
		t.Errorf("long ask not clipped: %d runes", n)
	}
	for i, s := range prep.Ask {
		if strings.TrimSpace(s) == "" || s != strings.TrimSpace(s) || strings.Contains(s, "  ") {
			t.Errorf("ask %d not sanitized: %q", i, s)
		}
	}
}

func TestInventedNumberInAskIsRejected(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{"interview_questions": replyAsk(`["Bütçeniz 500 milyon mu?"]`, goodQ)}}
	e, jobID, _ := newEngine(t, f)
	if _, err := e.Generate(ctx, jobID, false, ""); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("invented number in ask must be rejected, got %v", err)
	}
	if p, _ := e.Get(ctx, jobID); p != nil {
		t.Error("nothing may be stored after a rejected reply")
	}
}

func TestOldStoredPrepWithoutNewFieldsLoads(t *testing.T) {
	ctx := context.Background()
	e, jobID, _ := newEngine(t, &fakeRunner{})
	old := `{"questions":[{"id":"q1","kind":"company","text":"Neden biz?","why":"","skill":"","factIds":[],"grounded":false,
		"star":null,"prepare":"Şirketi araştır.","answer":"","answeredAt":"",
		"feedback":{"summary":"Eski geri bildirim","strengths":[],"improve":[],"unsupported":[],"at":"2026-12-16T10:00:00Z"}}],
		"generatedBy":"fake m"}`
	if err := e.Store.PutPrep(ctx, store.PrepRow{JobID: jobID, Data: old}); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Get(ctx, jobID)
	if err != nil || prep == nil {
		t.Fatalf("old prep: %+v err=%v", prep, err)
	}
	if prep.Ask == nil || len(prep.Ask) != 0 || prep.Language != "" {
		t.Errorf("old prep should default ask/language: %+v", prep)
	}
	if len(prep.Questions) != 1 || prep.Questions[0].Feedback == nil || prep.Questions[0].Feedback.Rubric != nil {
		t.Errorf("old feedback should load without rubric: %+v", prep.Questions)
	}
}

func TestFeedbackRubricAndCompanyContext(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{
		"interview_questions": reply(goodQ),
		"interview_feedback": `{"summary":"Güçlü ama sonuç eksik.","strengths":["Somut"],"improve":["Sonucu ekle"],"unsupported":[],
			"rubric":{"structure":4,"evidence":5,"result":2,"clarity":4,
			"structure_note":"STAR tamam.","evidence_note":"Olgulara dayanıyor.","result_note":"Sonuç eksik.","clarity_note":"Akıcı."}}`,
	}}
	e, jobID, _ := newEngine(t, f)
	if err := e.Store.SetCompanyNotes(ctx, store.EmployerSlug("Acme Robotics"), "Mülakatta sistem tasarımı sordular."); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Generate(ctx, jobID, false, "tr")
	if err != nil {
		t.Fatal(err)
	}
	qid := prep.Questions[len(prep.Questions)-1].ID
	if _, err := e.SaveAnswer(ctx, jobID, qid, "Sayfalama ekledim ve gecikmeyi 40 kat düşürdüm."); err != nil {
		t.Fatal(err)
	}
	out, err := e.Feedback(ctx, jobID, qid)
	if err != nil {
		t.Fatal(err)
	}
	fb := out.Questions[len(out.Questions)-1].Feedback
	if fb == nil || fb.Summary != "Güçlü ama sonuç eksik." || fb.Rubric == nil {
		t.Fatalf("feedback = %+v", fb)
	}
	if fb.Rubric.Structure != 4 || fb.Rubric.Evidence != 5 || fb.Rubric.Result != 2 || fb.Rubric.Clarity != 4 ||
		fb.Rubric.StructureNote != "STAR tamam." || fb.Rubric.ResultNote != "Sonuç eksik." {
		t.Errorf("rubric = %+v", fb.Rubric)
	}
	if len(fb.Unsupported) != 1 || !strings.Contains(fb.Unsupported[0], "40") {
		t.Errorf("number flag missing: %+v", fb.Unsupported)
	}
	if !strings.Contains(f.users["interview_feedback"], "Mülakatta sistem tasarımı sordular.") {
		t.Errorf("feedback prompt lacks company notes:\n%s", f.users["interview_feedback"])
	}
	// Old stored feedback without rubric loads back-compatibly.
	again, _ := e.Get(ctx, jobID)
	if again.Questions[len(again.Questions)-1].Feedback.Rubric == nil {
		t.Error("rubric should persist")
	}
}

func TestFeedbackRejectsOutOfRangeRubric(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{
		"interview_questions": reply(goodQ),
		"interview_feedback": `{"summary":"x","strengths":[],"improve":[],"unsupported":[],
			"rubric":{"structure":6,"evidence":3,"result":3,"clarity":3,"structure_note":"","evidence_note":"","result_note":"","clarity_note":""}}`,
	}}
	e, jobID, _ := newEngine(t, f)
	prep, err := e.Generate(ctx, jobID, false, "tr")
	if err != nil {
		t.Fatal(err)
	}
	qid := prep.Questions[len(prep.Questions)-1].ID
	if _, err := e.SaveAnswer(ctx, jobID, qid, "Kısa cevap."); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Feedback(ctx, jobID, qid); err == nil || !strings.Contains(err.Error(), "rubric structure") {
		t.Fatalf("out-of-range rubric must be rejected, got %v", err)
	}
}

func TestFeedbackLanguageFollowsPrep(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name         string
		lang         string
		promptPhrase string
		warning      string
		forbidden    string
	}{
		{"english", "en", "Output language: English (en)", "not appear in your profile", "profilinde"},
		{"turkish", "tr", "Output language: Turkish (tr)", "profilinde geçmiyor", "in your profile"},
	}
	defer i18n.SetCurrent(i18n.Current())
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The UI in the other language must not matter.
			i18n.SetCurrent(map[string]string{"en": "tr", "tr": "en"}[c.lang])
			f := &fakeRunner{answers: map[string]string{
				"interview_questions": reply(goodQ),
				"interview_feedback": `{"summary":"ok","strengths":[],"improve":[],"unsupported":[],
					"rubric":{"structure":3,"evidence":3,"result":3,"clarity":3,"structure_note":"a","evidence_note":"b","result_note":"c","clarity_note":"d"}}`,
			}}
			e, jobID, _ := newEngine(t, f)
			prep, err := e.Generate(ctx, jobID, false, c.lang)
			if err != nil {
				t.Fatal(err)
			}
			qid := prep.Questions[len(prep.Questions)-1].ID
			if _, err := e.SaveAnswer(ctx, jobID, qid, "I reduced latency by 40 percent."); err != nil {
				t.Fatal(err)
			}
			out, err := e.Feedback(ctx, jobID, qid)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(f.users["interview_feedback"], c.promptPhrase) {
				t.Errorf("feedback prompt missing %q:\n%s", c.promptPhrase, f.users["interview_feedback"])
			}
			if strings.Contains(f.systems["interview_feedback"], "Write the feedback in Turkish") {
				t.Errorf("feedback system prompt hardcodes Turkish:\n%s", f.systems["interview_feedback"])
			}
			fb := out.Questions[len(out.Questions)-1].Feedback
			if fb == nil || len(fb.Unsupported) == 0 {
				t.Fatalf("missing language warning: %+v", fb)
			}
			found := false
			for _, u := range fb.Unsupported {
				if strings.Contains(u, "40") && strings.Contains(u, c.warning) && !strings.Contains(u, c.forbidden) {
					found = true
				}
			}
			if !found {
				t.Errorf("warnings = %+v, want language %q with %q", fb.Unsupported, c.lang, c.warning)
			}
		})
	}
}
