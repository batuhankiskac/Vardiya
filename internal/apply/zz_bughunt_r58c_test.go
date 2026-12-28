package apply

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

func r58cAnswer(v *View, key string) string {
	for _, a := range v.Answers {
		if a.Key == key {
			return a.Text
		}
	}
	return ""
}

// Rebuilding the CV clears "the profile changed", while the answers still state
// the old salary, notice period and start.
func TestR58CStaleAnswersAfterCV(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		change  bool
		section string
	}{
		{"control: profile unchanged, CV rebuilt", false, "cv"},
		{"control: profile changed, nothing rebuilt", true, ""},
		{"control: profile changed, answers rebuilt", true, "answers"},
		{"profile changed, CV rebuilt", true, "cv"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, nil)
			p, _ := e.Profile()
			p.Preferences.CareerStage = profile.StageExperienced
			p.Preferences.SalaryExpectation, p.Preferences.NoticePeriod = "50.000 TL", "2 hafta"
			v, err := e.GenerateLocal(ctx, id, "tr", "")
			if err != nil {
				t.Fatal(err)
			}
			if got := r58cAnswer(v, QSalary); got != "50.000 TL" {
				t.Fatalf("salary %q", got)
			}
			if c.change {
				p.Preferences.SalaryExpectation, p.Preferences.NoticePeriod = "70.000 TL", "8 hafta"
			}
			if c.section != "" {
				if _, err := e.Regenerate(ctx, id, c.section, "", nil); err != nil {
					t.Fatal(err)
				}
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if got := r58cAnswer(v, QSalary); got != p.Preferences.SalaryExpectation && !v.Stale {
				t.Errorf("answers say %q and %q, the profile %q and %q, and nothing says the package is out of date",
					got, r58cAnswer(v, QNoticePeriod), p.Preferences.SalaryExpectation, p.Preferences.NoticePeriod)
			}
		})
	}
}

// The user's own summary stays in the language of the profile: a Turkish
// paragraph on top of an English CV, without any word about it.
func TestR58CSummaryLanguage(t *testing.T) {
	const tr = "On iki yıldır otel mutfaklarında çalışan aşçıyım ve son üç yıldır soğuk bölümünü yönetiyorum."
	const en = "Cook with twelve years in hotel kitchens and three years in charge of the cold section."
	for _, c := range []struct {
		name, summary, lang string
		warn                bool
	}{
		{"control: English summary, English CV", en, "en", false},
		{"control: Turkish summary, Turkish CV", tr, "tr", false},
		{"control: no summary", "", "en", false},
		{"Turkish summary, English CV", tr, "en", true},
		{"English summary, Turkish CV", en, "tr", true},
	} {
		e, id := newEngine(t, okRunner())
		p, _ := e.Profile()
		p.Preferences.CareerStage, p.Basics.Summary = profile.StageExperienced, c.summary
		ctx := context.Background()
		full, err := e.Generate(ctx, id, c.lang, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		printed := BuildCV(p, full.Application).Summary
		// Everything the screen can show about it: warnings beyond those of the same CV without a summary.
		p.Basics.Summary = ""
		without, _ := e.Get(ctx, id)
		p.Basics.Summary = c.summary
		with, _ := e.Get(ctx, id)
		told := len(with.Warnings) > len(without.Warnings)
		if c.warn && printed == c.summary && !told {
			t.Errorf("%s: the %s CV begins with %q, warnings %q", c.name, c.lang, printed, with.Warnings)
		}
		if !c.warn && (told || printed != c.summary) {
			t.Errorf("%s: printed %q, told %v", c.name, printed, told)
		}
	}
}

// A certificate or a project without bullets that the model did not pick is
// missing from the CV without a word, and the editor offers no way to add it.
func TestR58CUnpickedFacts(t *testing.T) {
	ctx := context.Background()
	for _, picked := range []bool{true, false} {
		r := okRunner()
		if picked { // control
			r.answers["apply_select"] = `{"fact_ids":["exp.atolye.b1","cert.ilkyardim","proj.portfolyo"],"skills":[],"rationale_tr":""}`
			r.answers["apply_rephrase"] = `{"bullets":[{"fact_id":"exp.atolye.b1","text":"Added endpoints to a Go REST service."}]}`
		}
		e, id := newEngine(t, r)
		p, _ := e.Profile()
		p.Certifications = []profile.Certification{{ID: "cert.ilkyardim", Name: "İlk Yardım Sertifikası"}}
		p.Projects = append(p.Projects, profile.Project{ID: "proj.portfolyo", Name: "Portfolyo Sitesi", URL: "https://ayse.example.com"})
		v, err := e.Generate(ctx, id, "tr", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		text := PlainTextCV(BuildCV(p, v.Application))
		known := strings.Join(v.Warnings, " ") + strings.Join(v.Selection.Dropped, " ")
		for _, a := range v.Addable {
			known += " " + a.FactID
		}
		for _, it := range v.Items { // offered with a box of its own
			known += " " + it.ID
		}
		for fid, name := range map[string]string{"cert.ilkyardim": "İlk Yardım Sertifikası", "proj.portfolyo": "Portfolyo Sitesi"} {
			if !strings.Contains(text, name) && !strings.Contains(known, fid) {
				t.Errorf("picked=%v: %q is not on the CV, not reported and not addable (%d addable)", picked, name, len(v.Addable))
			}
		}
		// Control: a bullet that was not picked can be added.
		if !strings.Contains(known, "exp.atolye.b2") {
			t.Errorf("picked=%v: exp.atolye.b2 cannot be added", picked)
		}
	}
}

// A student or new graduate who states a notice period is said to be free at once.
func TestR58CNoticeOfNewGraduate(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct{ stage, start, notice, want, line string }{
		{profile.StageExperienced, "2026-06", "2 hafta", "My notice period is 2 weeks.", "notice period: 2 hafta"}, // control
		{profile.StageNewGrad, "", "2 hafta", "My notice period is 2 weeks.", ""},                                  // control
		{profile.StageNewGrad, "2026-06", "", "I can start immediately.", "earliest start: immediately"},           // control
		{profile.StageNewGrad, "2026-06", "hemen", "I can start immediately.", ""},                                 // control
		{profile.StageNewGrad, "2026-06", "2 hafta", "My notice period is 2 weeks.", ""},
		{profile.StageStudent, "2026-06", "2 hafta", "My notice period is 2 weeks.", ""},
	} {
		p := profile.New()
		p.Preferences.CareerStage, p.Preferences.EarliestStart, p.Preferences.NoticePeriod = c.stage, c.start, c.notice
		if got := availabilityAnswer(p, model.Job{}, "en", now); got != c.want {
			t.Errorf("%s, start %q, notice %q: answer %q, want %q", c.stage, c.start, c.notice, got, c.want)
		}
		line := availabilityLine(p, model.Job{}, now)
		if c.line != "" && line != c.line || c.notice == "2 hafta" && strings.Contains(line, "immediately") {
			t.Errorf("%s, start %q, notice %q: the letter is told %q", c.stage, c.start, c.notice, line)
		}
	}
}

// A start date that is only a year is accepted by the profile, but is never over.
func TestR58CPastStartYear(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for start, want := range map[string]string{
		"2026-06": "Hemen başlayabilirim.",                          // control
		"2027-02": "Şubat 2027 tarihinden itibaren başlayabilirim.", // control
		"2027":    "2027 tarihinden itibaren başlayabilirim.",       // control
		"2026":    "Hemen başlayabilirim.",
		"2025":    "Hemen başlayabilirim.",
	} {
		p := profile.New()
		p.Preferences.EarliestStart = start
		if profile.HasErrors(profile.Validate(p)) {
			t.Fatalf("%s is refused by the profile", start)
		}
		if got := availabilityAnswer(p, model.Job{}, "tr", now); got != want {
			t.Errorf("start %s: %q, want %q", start, got, want)
		}
	}
}

// A bullet deleted from the profile is not printed on the CV any more, but a new
// letter, new answers and the LinkedIn text are still written from it.
func TestR58CDeletedFactInLetter(t *testing.T) {
	ctx := context.Background()
	const wrong = "Wrote an HTTP/1.1 server in C++98."
	const kept = "Added pagination and filtering endpoints"
	for _, deleted := range []bool{false, true} {
		r := okRunner()
		r.answers["apply_linkedin"] = `{"headline":"Go","about":"` + strings.Repeat("I extended a Go REST service. ", 8) + `","fact_ids":["exp.atolye.b1"]}`
		e, id := newEngine(t, r)
		p, _ := e.Profile()
		if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
			t.Fatal(err)
		}
		if deleted {
			p.Projects = nil
		}
		v, _ := e.Get(ctx, id)
		if cv := PlainTextCV(BuildCV(p, v.Application)); strings.Contains(cv, wrong) == deleted || !strings.Contains(cv, kept) {
			t.Fatalf("deleted=%v, CV:\n%s", deleted, cv) // control: the CV follows the profile
		}
		for _, s := range []string{"letter", "answers"} {
			if _, err := e.Regenerate(ctx, id, s, "", nil); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.LinkedIn(ctx, id, true); err != nil {
			t.Fatal(err)
		}
		for _, task := range []string{"apply_letter", "apply_answers", "apply_linkedin"} {
			if u := r.users[task]; strings.Contains(u, wrong) == deleted || !strings.Contains(u, kept) {
				t.Errorf("deleted=%v: %s is given the fact: %v", deleted, task, strings.Contains(u, wrong))
			}
		}
	}
}

// A profile address copied from the browser prints as %C5%9F.
func TestR58CLinkText(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	for url, want := range map[string]string{
		"https://www.linkedin.com/in/ayse-yilmaz/":                    "linkedin.com/in/ayse-yilmaz", // control
		"https://www.linkedin.com/in/ayşe-yılmaz":                     "linkedin.com/in/ayşe-yılmaz", // control
		"https://example.com/a%2Fb%20c":                               "example.com/a%2Fb%20c",       // control: no letters
		"https://www.linkedin.com/in/ay%C5%9Fe-y%C4%B1lmaz-4a5b6c7d/": "linkedin.com/in/ayşe-yılmaz-4a5b6c7d",
	} {
		p := profile.New()
		p.Basics.Name, p.Basics.Links = "Ayşe Yılmaz", []profile.Link{{Label: "LinkedIn", URL: url}}
		res, err := bin.Render(context.Background(), BuildCV(p, Application{Lang: "tr"}), pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		text, _, err := pdftext.ExtractRendered(context.Background(), res.PDF)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, want) {
			t.Errorf("%s prints %q, want %q", url, strings.TrimSpace(text), want)
		}
	}
}

// The box beside a certificate puts it on the CV and takes it off, and an edit of the bullets keeps it.
func TestR58CSetItem(t *testing.T) {
	ctx := context.Background()
	e, id := newEngine(t, okRunner())
	p, _ := e.Profile()
	p.Certifications = []profile.Certification{{ID: "cert.ilkyardim", Name: "İlk Yardım Sertifikası"}}
	v, err := e.Generate(ctx, id, "tr", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false} {
		if v, err = e.SetItem(ctx, id, "cert.ilkyardim", on); err != nil {
			t.Fatal(err)
		}
		var edits []BulletEdit
		for _, b := range v.Bullets {
			edits = append(edits, BulletEdit{b.FactID, b.Text})
		}
		if v, err = e.SaveCV(ctx, id, edits); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(PlainTextCV(BuildCV(p, v.Application)), "İlk Yardım"); got != on || v.Items[0].On != on {
			t.Errorf("on=%v: on the CV %v, box %v", on, got, v.Items[0].On)
		}
	}
	n := len(v.Selection.FactIDs)
	if v, err = e.SetItem(ctx, id, "exp.atolye", true); err != nil || len(v.Selection.FactIDs) != n { // not one of the boxes
		t.Errorf("a job was added: %v %v", v.Selection.FactIDs, err)
	}
}
