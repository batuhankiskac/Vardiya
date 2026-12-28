package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 70, reviewer B. A question without an answer stays empty after the user has
// written the answer into the bank, and nothing says so: R69B-1 refreshes only answers
// that had a text, and the bank is not part of the profile version.
func TestR70BEmptyAnswerAfterTheProfileWasFilled(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name          string
		before, after string
		bank          string // added to the answer bank afterwards
		typed         string
		want          string
	}{
		{"pay added to the answer bank", "", "", "60.000 TL", "", "60.000 TL"},
		{"control: pay added to the preferences (told as a changed profile)", "", "60.000 TL", "", "", "60.000 TL"},
		{"control: pay changed", "40.000 TL", "60.000 TL", "", "", "60.000 TL"},
		{"control: still nothing", "", "", "", "", ""},
		{"control: the user's own answer stays", "", "", "60.000 TL", "negotiable", "negotiable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			p, err := profile.Parse(testProfile)
			if err != nil {
				t.Fatal(err)
			}
			p.Answers, p.Preferences.SalaryExpectation = nil, c.before
			e.Profile = func() (*profile.Profile, error) { return p, nil }
			if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
				t.Fatal(err)
			}
			if c.typed != "" {
				if _, err := e.SaveAnswers(ctx, id, []AnswerEdit{{Key: QSalary, Text: c.typed}}); err != nil {
					t.Fatal(err)
				}
			}
			p.Preferences.SalaryExpectation = c.after
			if c.bank != "" {
				p.Answers = []profile.Answer{profileAnswer("a.pay", "What are your salary expectations?", c.bank)}
			}
			v, err := e.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range v.Answers {
				if a.Key == QSalary && a.Text != c.want && !v.Stale {
					t.Errorf("answer %q, want %q; note: %q; stale %v; warnings %q", a.Text, c.want, a.Note, v.Stale, v.Warnings)
				}
			}
		})
	}
}
