package interview

import (
	"context"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"testing"
	"time"
)

func TestBughuntR26Years(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ), "interview_feedback": `{"summary":"ok","strengths":[],"improve":[],"unsupported":[],"rubric":{"structure":3,"evidence":3,"result":3,"clarity":3,"structure_note":"","evidence_note":"","result_note":"","clarity_note":""}}`}}
	e, id, _ := newEngine(t, f)
	p, _ := profile.Parse("schema_version: 1\nbasics: {name: A}\nexperience:\n  - {id: exp.atolye, company: X, role: Accountant, type: full_time, start: \"2020-01\", bullets: [{id: exp.atolye.b1, text: Kept the books}]}\n")
	now := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	e.Profile = func() (*profile.Profile, error) { return p, nil }
	pr, err := e.Generate(ctx, id, false, "en")
	if err != nil {
		t.Fatal(err)
	}
	q := pr.Questions[0].ID
	if _, err := e.SaveAnswer(ctx, id, q, "I have 6 years of experience as an accountant."); err != nil {
		t.Fatal(err)
	}
	pr, err = e.Feedback(ctx, id, q)
	if err != nil {
		t.Fatal(err)
	}
	if u := pr.Questions[0].Feedback.Unsupported; len(u) > 0 {
		t.Errorf("%v (years=%v)", u, profile.ExperienceYears(p, now))
	}
}
