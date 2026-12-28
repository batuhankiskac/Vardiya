package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 63, reviewer B.

func r63bErrors(p *profile.Profile, text string, qa ...profile.QA) (out []string) {
	for _, f := range apply.CheckFromAnswers(p, "exp.a.b1", text, profile.EvidenceText(qa)) {
		if f.Severity == "error" {
			out = append(out, f.Message)
		}
	}
	return out
}

// The question is the model's own text: a figure or tool that only stands there
// must not support the new bullet.
func TestR63BQuestionIsNoEvidence(t *testing.T) {
	p, err := profile.Parse((`basics: {name: Deniz Kaya}
experience:
  - id: exp.a
    company: Acme
    role: Nurse
    start: 2022-01
    bullets:
      - {id: exp.a.b1, text: "Cared for patients."}
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, text string
		qa         profile.QA
		flagged    bool
	}{
		{"figure only in the question", "Cared for 50 patients per shift.", profile.QA{Question: "How many patients per shift, e.g. 20 or 50?", Answer: "I do not remember"}, true},
		{"tool only in the question", "Cared for patients and kept records in Kubernetes.", profile.QA{Question: "Did you use Kubernetes?", Answer: "no"}, true},
		{"control: figure nowhere", "Cared for 70 patients per shift.", profile.QA{Question: "How many patients per shift?", Answer: "I do not remember"}, true},
		{"control: figure in the answer", "Cared for 12 patients per shift.", profile.QA{Question: "How many patients per shift?", Answer: "12"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := r63bErrors(p, c.text, c.qa); (len(got) > 0) != c.flagged {
				t.Errorf("errors = %q, want flagged = %v", got, c.flagged)
			}
		})
	}
}
