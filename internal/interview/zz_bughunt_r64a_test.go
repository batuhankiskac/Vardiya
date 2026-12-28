package interview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The outline of an answer is checked against the cited bullet. A figure that only the
// question of the strengthening names is not the user's.
func TestR64AOutlineFromTheQuestion(t *testing.T) {
	for _, c := range []struct {
		answer, figure string
		ok             bool
	}{
		{"12", "12", true},                 // control
		{"I do not remember", "70", false}, // control: nowhere
		{"I do not remember", "50", false}, // only in the question
	} {
		p := &profile.Profile{Experience: []profile.Experience{{ID: "exp.a", Role: "Nurse", Company: "Acme", Bullets: []profile.Bullet{{ID: "exp.a.b1", Text: "Cared for patients",
			Evidence: profile.EvidenceText([]profile.QA{{Question: "How many patients per shift, e.g. 20 or 50?", Answer: c.answer}})}}}}}
		q := `{"kind":"behavioral","text":"Tell me about a shift","why":"w","skill":"s","fact_ids":["exp.a.b1"],"star":{"situation":"On the ward","task":"Care","action":"Cared for ` + c.figure + ` patients per shift","result":"Good"},"prepare":""}`
		raw := json.RawMessage(fmt.Sprintf(`{"questions":[%s],"ask":[]}`, strings.TrimSuffix(strings.Repeat(q+",", minQuestions), ",")))
		if err := validator(factIndex(p), nil)(raw); (err == nil) != c.ok {
			t.Errorf("answer %q, outline with %s patients: accepted = %v, want %v (%v)", c.answer, c.figure, err == nil, c.ok, err)
		}
	}
}
