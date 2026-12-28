package interview

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 69, reviewer B. The preparation for a posting the employer has rewritten is
// shown as current; only a changed profile is told.
func TestR69BPrepOfARewrittenPosting(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, text string
		profile    bool
		stale      bool
	}{
		{"control: posting unchanged", "Work with Go and Kubernetes.", false, false},
		{"control: only a number changed", "Work with Go and Kubernetes. 17", false, false},
		{"control: profile changed", "Work with Go and Kubernetes.", true, true},
		{"posting rewritten", "Drive to customers in Ankara, repair forklifts at night and train new technicians.", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, p := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
			if _, err := e.Generate(ctx, id, false, ""); err != nil {
				t.Fatal(err)
			}
			j, err := e.Store.GetJob(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			j.DescriptionText = c.text
			if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			if c.profile {
				p.Preferences.SalaryExpectation = "60.000 TL"
			}
			if j, _ = e.Store.GetJob(ctx, id); j.DescriptionText != c.text {
				t.Fatalf("setup: text not taken: %q", j.DescriptionText)
			}
			prep, err := e.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if prep.Stale != c.stale {
				t.Errorf("stale = %v, want %v", prep.Stale, c.stale)
			}
		})
	}
}
