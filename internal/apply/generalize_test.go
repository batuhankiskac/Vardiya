package apply

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

var genNow = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

func exampleProfile(t *testing.T, name string) *profile.Profile {
	t.Helper()
	text, ok := docs.Example(name)
	if !ok {
		t.Fatalf("no example %q", name)
	}
	p, err := profile.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func headings(cv typst.CV) []string {
	var out []string
	for _, s := range cv.Sections {
		out = append(out, s.Heading)
	}
	return out
}

func TestCVOrderByCareerStage(t *testing.T) {
	nurse := exampleProfile(t, "nurse")
	app := Application{Lang: "tr", Bullets: []Bullet{{FactID: "exp.ornekhastane.b1", Text: "12 yataklı ünitede vardiya başına 3 hastaya baktı."}}}
	cv := BuildCVAt(nurse, app, genNow)
	got := strings.Join(headings(cv), " | ")
	if got != "Deneyim | Eğitim | Ehliyet ve Lisanslar | Beceriler | Diller" {
		t.Errorf("experienced order: %s", got)
	}
	if !strings.Contains(cv.Summary, "8 yıllık") {
		t.Errorf("summary paragraph missing: %q", cv.Summary)
	}
	txt := PlainTextCV(cv)
	for _, want := range []string{"Sürücü belgesi (B)", "Hemşirelik diploması tescili", "8 yıllık deneyimi"} {
		if !strings.Contains(txt, want) {
			t.Errorf("plain CV lacks %q:\n%s", want, txt)
		}
	}
	en := BuildCVAt(nurse, Application{Lang: "en", Bullets: app.Bullets}, genNow)
	if !strings.Contains(PlainTextCV(en), "Driving licence (Class B)") || !strings.Contains(PlainTextCV(en), "LICENCES") {
		t.Errorf("english licence section:\n%s", PlainTextCV(en))
	}

	student := exampleProfile(t, "student")
	scv := BuildCVAt(student, Application{Lang: "en", Bullets: []Bullet{{FactID: "exp.atolye.b1", Text: "Added pagination."}, {FactID: "proj.webserv.b1", Text: "Wrote a server."}}}, genNow)
	if h := headings(scv); h[0] != "Education" || h[1] != "Experience" || h[2] != "Projects" {
		t.Errorf("student order: %v", h)
	}
	if scv.Summary != "" {
		t.Error("student CV has no summary paragraph")
	}
}

func TestExperienceTypeLabels(t *testing.T) {
	for typ, want := range map[string][2]string{"apprenticeship": {"Çıraklık", "Apprenticeship"}, "seasonal": {"Sezonluk", "Seasonal"}, "self_employed": {"Serbest meslek", "Self-employed"}} {
		if experienceType(typ, "tr") != want[0] || experienceType(typ, "en") != want[1] {
			t.Errorf("%s: %q / %q", typ, experienceType(typ, "tr"), experienceType(typ, "en"))
		}
	}
}

// A faithful English rewording of a Turkish nurse or accountant bullet must
// not be flagged as fabrication; an invented tool still is.
func TestNonTechRephraseNotFlagged(t *testing.T) {
	nurse := exampleProfile(t, "nurse")
	lx := NewLexicon(nurse)
	ok := []struct{ id, text string }{
		{"exp.ornekhastane.b1", "Provided patient care to 3 patients per shift in a 12-bed internal medicine intensive care unit using HBYS."},
		{"exp.ornekhastane.b3", "Gave unit orientation to 6 nurses who joined the ward."},
		{"exp.ornektip.b1", "Handled patient admission, discharge education and nursing records in a 30-bed internal medicine ward."},
	}
	for _, c := range ok {
		if fl := Check(lx, c.text, corpusFor(nurse, []string{c.id}, nil)); HasErrors(fl) {
			t.Errorf("%s flagged: %s", c.id, kinds(fl))
		}
	}
	if fl := Check(lx, "Managed patient records in SAP for 3 patients per shift.", corpusFor(nurse, []string{"exp.ornekhastane.b1"}, nil)); !strings.Contains(kinds(fl), "error:tech:SAP") {
		t.Errorf("invented SAP must be an error: %s", kinds(fl))
	}

	acc := exampleProfile(t, "accountant")
	lx = NewLexicon(acc)
	if fl := Check(lx, "Performed the monthly close and trial balance checks for 3 companies in Logo Tiger and Microsoft Excel.", corpusFor(acc, []string{"exp.ornekgida.b1"}, nil)); HasErrors(fl) {
		t.Errorf("accountant rephrase flagged: %s", kinds(fl))
	}
	if fl := Check(lx, "Processed invoices in Netsis for over 40 clients.", corpusFor(acc, []string{"exp.ornekmusavirlik.b1"}, nil)); !strings.Contains(kinds(fl), "error:tech:Netsis") {
		t.Errorf("invented Netsis must be an error: %s", kinds(fl))
	}
	// Ordinary words that are tech names in the tech pack ("Express",
	// "Spring") are not detected for a non-technical profile.
	if fl := Check(lx, "Express delivery of month-end reports for 3 companies; Spring close calendar.", corpusFor(acc, []string{"exp.ornekgida.b1"}, nil)); strings.Contains(kinds(fl), ":tech:") {
		t.Errorf("tech-pack homonyms must be ignored for a non-tech profile: %s", kinds(fl))
	}
}

func TestProfessionalSynonymsMatchKeywords(t *testing.T) {
	nurse := exampleProfile(t, "nurse")
	kws := Keywords(nurse, model.Job{SkillsRequired: []string{"Patient care", "Driving licence", "SAP"}}, "")
	st := map[string]string{}
	for _, k := range kws {
		st[k.Term] = k.Status
	}
	if st["Patient care"] == KWMissing || st["Driving licence"] == KWMissing || st["SAP"] != KWMissing {
		t.Errorf("keyword statuses: %v", st)
	}
}

func TestProfileOnlyAnswers(t *testing.T) {
	acc := exampleProfile(t, "accountant")
	j := model.Job{Title: "Muhasebe Uzmanı", Company: "Örnek", DescriptionText: "B sınıfı ehliyet sahibi, askerlik hizmetini tamamlamış, seyahat engeli olmayan, vardiyalı çalışabilecek adaylar."}
	g := &Generator{LLM: &fakeRunner{answers: map[string]string{"apply_answers": `{"answers":[]}`}}, Now: func() time.Time { return genNow }}
	as, err := g.Answers(context.Background(), acc, j, "tr", nil, Selection{})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]AnswerItem{}
	for _, a := range as {
		by[a.Key] = a
	}
	check := func(key, src, contains string) {
		t.Helper()
		a, ok := by[key]
		if !ok {
			t.Errorf("%s not listed", key)
			return
		}
		if a.Source != src || !strings.Contains(a.Text, contains) {
			t.Errorf("%s: %+v", key, a)
		}
	}
	check(QSalary, SourceProfile, "Görüşmede")
	check(QNoticePeriod, SourceProfile, "4 hafta")
	check(QDrivingLicence, SourceProfile, "B sınıfı")
	check(QMilitary, SourceProfile, "Tamamlandı")
	check(QTravel, SourceProfile, "seyahat")
	check(QShiftWork, SourceEmpty, "") // not stated in the profile: left for the user
	if by[QShiftWork].Note == "" {
		t.Error("an empty profile answer must say what is missing")
	}
	if _, ok := by[QRelocation]; ok {
		t.Error("relocation is not raised by the posting and must not be listed")
	}
	if a := by[QAvailability]; strings.Contains(a.Text, "staj") {
		t.Errorf("no internship sentence for an experienced profile: %+v", a)
	}
}

func TestInternshipLengthOnlyForStudentInternships(t *testing.T) {
	p := exampleProfile(t, "student")
	intern := model.Job{Title: "Backend Intern", EmploymentType: model.EmploymentInternship}
	full := model.Job{Title: "Backend Developer", EmploymentType: model.EmploymentFullTime}
	if !strings.Contains(availabilityAnswer(p, intern, "en", genNow), "internship") {
		t.Error("student + internship posting must state the internship length")
	}
	if strings.Contains(availabilityAnswer(p, full, "en", genNow), "internship") {
		t.Error("full-time posting must not state an internship length")
	}
	if strings.Contains(availabilityLine(p, full, genNow), "internship") || !strings.Contains(availabilityLine(p, intern, genNow), "internship") {
		t.Error("letter availability line gating")
	}
}
