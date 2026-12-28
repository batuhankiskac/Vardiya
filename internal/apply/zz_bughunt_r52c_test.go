// file: internal/apply/zz_bughunt_r52c_test.go
package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The motivation note typed on the first screen is the user's own text. When
// only the letter call fails, the package is stored and the note is gone.
func TestR52FailedLetterKeepsTheNote(t *testing.T) {
	ctx := context.Background()
	const note = "My grandmother was cared for on this ward."
	r := okRunner()
	e, id := newEngine(t, r)
	v, err := e.Generate(ctx, id, "en", note, nil)
	if err != nil || v.Letter.Note != note { // control: a letter that works stores it
		t.Fatalf("control: note %q, %v", v.Letter.Note, err)
	}

	r = okRunner()
	r.answers["apply_letter"] = `{}`
	e, id = newEngine(t, r)
	v, err = e.Generate(ctx, id, "en", note, nil)
	if err != nil || len(v.Bullets) == 0 || v.Letter.Text != "" || len(v.Warnings) == 0 {
		t.Fatalf("control: the CV is stored and the failure told: %+v, %v", v, err)
	}
	if v.Letter.Note != note {
		t.Errorf("note after a failed letter = %q, want %q", v.Letter.Note, note)
	}
}

// One word ("experience", "maaş", "shift", "driving") was enough for another
// question of the answer bank to answer the form.
func TestR52BankAnswersOfOtherQuestions(t *testing.T) {
	def := func(key string) questionDef {
		for _, q := range questions {
			if q.Key == key {
				return q
			}
		}
		for _, q := range profileQuestions {
			if q.Key == key {
				return q.questionDef
			}
		}
		t.Fatal(key)
		return questionDef{}
	}
	for _, c := range []struct {
		key, lang, question string
		want                bool
	}{
		{QExperience, "en", "What relevant experience do you have?", true},
		{QExperience, "tr", "Bu pozisyonla ilgili deneyimin nedir?", true},
		{QExperience, "tr", "İş deneyiminizden bahseder misiniz?", true},
		{QSalary, "tr", "Maaş beklentiniz nedir?", true},
		{QShiftWork, "en", "Can you work shifts?", true},
		{QDrivingLicence, "en", "Do you have a driving licence?", true},
		{QExperience, "en", "Do you have experience with Excel?", false},
		{QExperience, "tr", "SAP deneyimin var mı?", false},
		{QExperience, "en", "How many years of experience do you have?", false},
		{QSalary, "tr", "Maaş bordrosu hazırladın mı?", false},
		{QShiftWork, "en", "Tell us about a difficult shift.", false},
		{QDrivingLicence, "en", "What is driving you to change your career?", false},
	} {
		p := &profile.Profile{Answers: []profile.Answer{{ID: "a1", Question: c.question, Answer: "Yes, two years."}}}
		if _, ok := matchBank(p, def(c.key), c.lang, map[string]bool{}); ok != c.want {
			t.Errorf("%s answered by %q = %v, want %v", c.key, c.question, ok, c.want)
		}
	}
}

// The notice period is kept out of a form in the other language (AP-97); pay
// and military status were copied into it as they are.
func TestR52ProfileAnswersInTheFormsLanguage(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Preferences.NoticePeriod = "iki ay, projeye bağlı"
	p.Preferences.SalaryExpectation = "aylık net 60.000 TL, yemek hariç"
	p.Basics.MilitaryStatus = "2027'ye kadar tecilli"
	for _, key := range []string{QNoticePeriod, QSalary, QMilitary} {
		if s, _ := profileAnswerFor(p, key, "tr"); s == "" {
			t.Errorf("control: %s has no Turkish answer", key)
		}
	}
	if s, _ := profileAnswerFor(p, QNoticePeriod, "en"); s != "" {
		t.Fatalf("control: notice period in an English form = %q", s)
	}
	for _, key := range []string{QSalary, QMilitary} {
		if s, _ := profileAnswerFor(p, key, "en"); s != "" {
			t.Errorf("%s in an English form = %q", key, s)
		}
	}
}

// A correct translation of a title-cased term is a warning in the package and
// in the LinkedIn text, but a red error in the CV of the other language.
func TestR52TranslatedNamesInTheOtherCV(t *testing.T) {
	ctx := context.Background()
	r := okRunner()
	e, id := newEngine(t, r)
	r26Typst(t, e)
	p, _ := e.Profile()
	p.Experience[0].Bullets[0].Text = "Kapasiteli Araç Rotalama Problemi için Go ile bir servis yazdı."
	const en = "Wrote a Go service for the Capacitated Vehicle Routing Problem."
	r.answers["apply_rephrase"] = `{"bullets":[{"fact_id":"exp.atolye.b1","text":"` + en + `"},{"fact_id":"proj.webserv.b1","text":"Wrote an HTTP/1.1 server in C++98."}]}`
	r.answers["apply_entail"] = `{"results":[{"id":"exp.atolye.b1","verdict":"supported","reason":""},{"id":"proj.webserv.b1","verdict":"supported","reason":""}]}`
	v, err := e.Generate(ctx, id, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if k := kinds(v.BulletViews[0].Flags); strings.Contains(k, "error:") || !strings.Contains(k, "warn:proper") {
		t.Fatalf("control: the English package has %s", k)
	}
	if err := e.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenerateLocal(ctx, id, "tr", ""); err != nil {
		t.Fatal(err)
	}
	r.answers["apply_rephrase"] = `{"bullets":[{"fact_id":"exp.atolye.b1","text":"` + en + `"},{"fact_id":"exp.atolye.b2","text":"Ran the tests in CI."},{"fact_id":"proj.webserv.b1","text":"Wrote an HTTP/1.1 server in C++98."}]}`
	o, err := e.LangVariant(ctx, id, "en", false)
	if err != nil {
		t.Fatal(err)
	}
	if o.FlagErrors != 0 {
		for _, b := range o.Bullets {
			t.Logf("%s: %s", b.Text, kinds(b.Flags))
		}
		t.Errorf("the English CV of the export tab has %d errors", o.FlagErrors)
	}
}
