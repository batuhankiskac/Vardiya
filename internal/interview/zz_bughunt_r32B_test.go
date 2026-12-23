package interview

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// A number that repeats the question is no claim about the person.
func TestBughuntR32BNumberOfTheQuestion(t *testing.T) {
	ctx := context.Background()
	var r map[string]any
	if err := json.Unmarshal([]byte(reply(goodQ)), &r); err != nil {
		t.Fatal(err)
	}
	r["questions"].([]any)[0].(map[string]any)["text"] = "Where do you see yourself in 17 years?"
	b, _ := json.Marshal(r)
	f := &fakeRunner{answers: map[string]string{"interview_questions": string(b), "interview_feedback": `{"summary":"ok","strengths":[],"improve":[],"unsupported":[],"rubric":{"structure":3,"evidence":3,"result":3,"clarity":3,"structure_note":"","evidence_note":"","result_note":"","clarity_note":""}}`}}
	e, id, _ := newEngine(t, f)
	pr, err := e.Generate(ctx, id, false, "en")
	if err != nil {
		t.Fatal(err)
	}
	q := pr.Questions[0].ID
	if _, err := e.SaveAnswer(ctx, id, q, "In 17 years I want to lead a team, as I led 93 people before."); err != nil {
		t.Fatal(err)
	}
	if pr, err = e.Feedback(ctx, id, q); err != nil {
		t.Fatal(err)
	}
	if u := strings.Join(pr.Questions[0].Feedback.Unsupported, "\n"); strings.Contains(u, "17") || !strings.Contains(u, "93") {
		t.Errorf("unsupported: %q, want only 93", u)
	}
}
