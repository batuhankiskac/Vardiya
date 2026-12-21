package apply

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The CV prints a skill under its name in the CV language; the readability
// report must look for that name, not for the base name.
func TestBughuntR11BATSSkillNameInCVLanguage(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst binary not installed")
	}
	ctx := context.Background()
	e, jobID := newEngine(t, okRunner())
	src := strings.Replace(testProfile, "{name: Go, aliases: [Golang]}", "{id: skill.go, name: Go dili, name_en: Golang}", 1)
	if src == testProfile {
		t.Fatal("setup: skill.go not found in the profile")
	}
	p, err := profile.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	e.Profile = func() (*profile.Profile, error) { return p, nil }
	if _, err := e.Generate(ctx, jobID, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.CheckATS(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rep.Text, "Golang") {
		t.Fatalf("setup: the CV does not show the skill:\n%s", rep.Text)
	}
	for _, c := range rep.Checks {
		if c.Name == i18n.L("apply.ats.skills") && !c.OK {
			t.Errorf("the CV shows the skill as \"Golang\" but the report says it is missing: %q", c.Detail)
		}
	}
}

// Editing one bullet after switching the profile variant must not delete the
// other bullets the user still sees in the editor.
func TestBughuntR11BSaveCVAfterVariantSwitch(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, okRunner())
	v, err := e.Generate(ctx, jobID, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.BulletViews) != 2 {
		t.Fatalf("setup: %d bullets", len(v.BulletViews))
	}
	// The other variant has no such project.
	p2, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	p2.Projects = nil
	e.Profile = func() (*profile.Profile, error) { return p2, nil }
	got, err := e.Get(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range got.BulletViews {
		t.Logf("editor shows %s %q", b.FactID, b.Text)
	}
	var edits []BulletEdit
	for _, b := range got.BulletViews {
		text := b.Text
		if b.FactID == "exp.atolye.b1" {
			text = "Added pagination to a Go REST service."
		}
		edits = append(edits, BulletEdit{FactID: b.FactID, Text: text})
	}
	if _, err := e.SaveCV(ctx, jobID, edits); err != nil {
		t.Fatal(err)
	}
	// Back on the first variant.
	p1, _ := profile.Parse(testProfile)
	e.Profile = func() (*profile.Profile, error) { return p1, nil }
	back, err := e.Get(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.BulletViews) != 2 {
		t.Errorf("one edit under another variant deleted a bullet for good: %d left", len(back.BulletViews))
	}
}

func TestBughuntR11BBankNoteInEnglish(t *testing.T) {
	i18n.SetCurrent("en")
	defer i18n.SetCurrent("tr")
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	p.Answers = append(p.Answers, profile.Answer{ID: "ans.x", Question: "What are your salary expectations?", Answer: "Open to discussion."})
	items, _ := baseAnswers(p, model.Job{Title: "Intern", Company: "Acme", Language: "en"}, "en", time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC))
	found := false
	for _, it := range items {
		if it.Source == SourceBank {
			found = true
			if strings.Contains(it.Note, "bankandan") {
				t.Errorf("English UI shows the Turkish note %q", it.Note)
			}
		}
	}
	if !found {
		t.Fatalf("setup: no bank answer used: %+v", items)
	}
}

func TestBughuntR11BCertificationDateFormat(t *testing.T) {
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	p.Certifications = []profile.Certification{{ID: "cert.x", Name: "CKA", Date: "2025-06"}}
	cv := BuildCV(p, Application{Lang: "en", Selection: Selection{FactIDs: []string{"cert.x"}, Skills: []string{}}})
	txt := CVText(cv) + PlainTextCV(cv)
	if !strings.Contains(txt, "CKA") {
		t.Fatal("setup")
	}
	if strings.Contains(txt, "2025-06") {
		t.Errorf("certification date printed raw:\n%s", txt)
	}
}

// "üç", "altı" and "yedi" of a Turkish fact ground "three", "six" and "seven".
func TestBughuntR11BTurkishNumberWordsGroundTranslation(t *testing.T) {
	lx := NewLexicon(nil)
	for _, c := range [][2]string{
		{"Dört kişilik ekipte REST servisi yazdı.", "Wrote a REST service in a team of four."}, // control
		{"Üç kişilik ekipte REST servisi yazdı.", "Wrote a REST service in a team of three."},
		{"Altı kişilik ekipte REST servisi yazdı.", "Wrote a REST service in a team of six."},
		{"Yedi kişilik ekipte REST servisi yazdı.", "Wrote a REST service in a team of seven."},
	} {
		if fs := Check(lx, c[1], Corpus{Source: []string{c[0]}, Profile: []string{c[0]}}); HasErrors(fs) {
			t.Errorf("faithful translation of %q flagged as invented: %+v", c[0], fs)
		}
	}
}

func TestBughuntR11BValidatorMessagesInEnglish(t *testing.T) {
	i18n.SetCurrent("en")
	defer i18n.SetCurrent("tr")
	c := Corpus{Source: []string{"Wrote a service."}, Profile: []string{"Wrote a service.", "Docker"}}
	for _, txt := range []string{"Wrote a service with Docker.", "Wrote a service at Zyntegra.", "Spearheaded a service."} {
		for _, f := range Check(NewLexicon(nil), txt, c) {
			t.Logf("%s", f.Message)
			for _, w := range []string{"profilde", "kaynakta"} {
				if strings.Contains(f.Message, w) {
					t.Errorf("English UI shows %q", f.Message)
				}
			}
		}
	}
}
