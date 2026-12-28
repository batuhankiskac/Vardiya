package interview

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r70aRunner struct {
	*fakeRunner
	during func()
}

func (r *r70aRunner) Run(ctx context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	resp, err := r.fakeRunner.Run(ctx, t, req)
	if r.during != nil {
		r.during()
	}
	return resp, err
}

// Round 70, reviewer A. The posting is fetched again, rewritten, while the model writes
// the questions from its old text.
func TestR70APostingRewrittenDuringTheCall(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name                  string
		before, during, after bool
		stale                 bool
	}{
		{"during the call", false, true, false, true},
		{"control: before the call", true, false, false, false},
		{"control: after the call", false, false, true, true},
		{"control: never", false, false, false, false},
	} {
		f := &r70aRunner{fakeRunner: &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}}}
		e, id, _ := newEngine(t, f.fakeRunner)
		e.LLM = f
		if _, err := e.Generate(ctx, id, false, ""); err != nil {
			t.Fatal(err)
		}
		rewrite := func() {
			j, err := e.Store.GetJob(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			j.DescriptionText = "Drive to customers in Ankara, repair forklifts at night and train new technicians."
			if _, err := e.Store.ApplyFetch(ctx, "acme", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
		}
		if c.before {
			rewrite()
		}
		if c.during {
			f.during = rewrite
		}
		if _, err := e.Generate(ctx, id, true, ""); err != nil {
			t.Fatal(err)
		}
		if c.after {
			rewrite()
		}
		p, err := e.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Stale != c.stale {
			t.Errorf("%s: stale = %v, want %v", c.name, p.Stale, c.stale)
		}
	}
}
