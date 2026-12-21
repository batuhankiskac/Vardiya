package interview

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// IV-3: "12000" and "12.000" are the same number.
func TestBughuntIV3(t *testing.T) {
	ctx := context.Background()
	f := &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ),
		"interview_feedback": `{"summary":"ok","strengths":[],"improve":[],"unsupported":[]}`}}
	e, jobID, _ := newEngine(t, f)
	p, err := profile.Parse(strings.Replace(testProfile, "C++98 ile HTTP/1.1 sunucusu yazdı.", "Günde 12.000 istek karşılayan sunucu yazdı.", 1))
	if err != nil {
		t.Fatal(err)
	}
	e.Profile = func() (*profile.Profile, error) { return p, nil }
	if _, err := e.Generate(ctx, jobID, false, "tr"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SaveAnswer(ctx, jobID, "q1", "Sunucum günde 12000 istek karşıladı."); err != nil {
		t.Fatal(err)
	}
	prep, err := e.Feedback(ctx, jobID, "q1")
	if err != nil {
		t.Fatal(err)
	}
	if u := prep.Questions[0].Feedback.Unsupported; len(u) != 0 {
		t.Fatalf("number stated by the profile flagged as unsupported: %v", u)
	}
}
