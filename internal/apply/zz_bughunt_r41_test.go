package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

const r41Profile = `
basics:
  name: Ayşe Örnek
  email: a@example.com
experience:
  - company: City Hospital
    role: Nurse
    start: 2022-01
    bullets:
      - text: Cared for patients in the intensive care unit.
projects:
  - name: Triage Dashboard
    tech: [Go, Kubernetes]
certifications:
  - name: ACLS Advanced Cardiac Life Support
    issuer: AHA
    date: 2025-03
`

func TestBughuntR41LocalDropsCertsAndBareProjects(t *testing.T) {
	p, err := profile.Parse(r41Profile)
	if err != nil {
		t.Fatal(err)
	}
	j := model.Job{Title: "ICU Nurse", Language: "en", DescriptionText: "ACLS certification required. Kubernetes, Go. Intensive care."}
	sel, bl := LocalCV(p, j)
	cv := BuildCV(p, Application{Lang: "en", Selection: sel, Bullets: bl})
	text := CVText(cv)
	for _, want := range []string{"Advanced Cardiac Life Support", "Triage Dashboard"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q missing from the local CV (selection %v)", want, sel.FactIDs)
		}
	}
}

func TestBughuntR41AnswersWithoutProvider(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, noRoute{t})
	p, _ := e.Profile()
	p.Preferences.EarliestStart, p.Preferences.NoticePeriod = "", ""
	p.Answers = nil
	v, err := e.GenerateLocal(ctx, jobID, "en", "")
	if err != nil {
		t.Fatal(err)
	}
	get := func(v *View) string {
		for _, a := range v.AnswerViews {
			if a.Key == QAvailability {
				return a.Text
			}
		}
		return "<none>"
	}
	t.Logf("before: %q", get(v))
	// The user follows the note and fills in the profile.
	p.Preferences.NoticePeriod = "two weeks"
	if v2, err := e.Regenerate(ctx, jobID, "answers", "", nil); err != nil {
		t.Logf("regenerate answers: %v", err)
		t.Errorf("answers cannot be rebuilt from the profile without a provider")
	} else if get(v2) == "" {
		t.Error("still empty after regenerate")
	}
	v3, err := e.GenerateLocal(ctx, jobID, "en", "")
	if err != nil {
		t.Fatal(err)
	}
	if get(v3) == "" {
		t.Error("availability still empty after building the package again")
	}
}

func TestBughuntR41OwnLetterFlagged(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, noRoute{t})
	if _, err := e.GenerateLocal(ctx, jobID, "en", ""); err != nil {
		t.Fatal(err)
	}
	v, err := e.SaveLetter(ctx, jobID, "Dear Hiring Team,\n\nI would like to apply for this role and look forward to hearing from you.\n\nKind regards,\nAyşe Örnek")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.LetterFlags) != 0 {
		t.Errorf("own letter flagged: %+v (errors %d, warns %d)", v.LetterFlags, v.FlagErrors, v.FlagWarns)
	}
}
