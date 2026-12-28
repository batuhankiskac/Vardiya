package autopilot

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// duringMatch does something of the user's while the batch is scored.
type duringMatch struct {
	Matcher
	do func()
}

func (d duringMatch) RunExclusive(ctx context.Context, req match.RunRequest) (match.Result, error) {
	res, err := d.Matcher.RunExclusive(ctx, req)
	d.do()
	return res, err
}

// Round 73, reviewer B. What the user does to a job while the autopilot scores it.
func TestR73BUserActsWhileTheAutopilotScores(t *testing.T) {
	const dup, kept = "Go Engineer Intern", "Backend Developer Intern"
	for _, c := range []struct {
		name string
		do   func(e *env)
		want bool // the second job is announced
	}{
		{"merged into the other one", func(e *env) {
			if err := e.st.MergeJobs(ctx, e.ids[dup], e.ids[kept], "2026-12-16T06:40:00Z"); err != nil {
				e.t.Fatal(err)
			}
		}, false},
		{"control: nothing done", func(*env) {}, true},
		{"control: hidden", func(e *env) {
			if err := e.st.SetUserState(ctx, e.ids[dup], model.StateHidden); err != nil {
				e.t.Fatal(err)
			}
		}, false},
		{"control: applied", func(e *env) {
			if err := e.st.SetUserState(ctx, e.ids[dup], model.StateApplied); err != nil {
				e.t.Fatal(err)
			}
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
			e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
			e.mustRun("fetch")
			e.ext.complete(t, e.ids[kept], e.ids[dup])
			e.run.Match = duringMatch{e.eng, func() { c.do(e) }}
			e.mustRun("tick")
			if len(e.sent) != 1 || !strings.Contains(e.sent[0], kept) {
				t.Fatalf("setup: the kept job is not announced: %q", e.sent)
			}
			if got := strings.Contains(e.sent[0], dup); got != c.want {
				t.Errorf("announced = %v, want %v: %q", got, c.want, e.sent)
			}
		})
	}
}
