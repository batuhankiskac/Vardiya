package autopilot

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

// Round 81, reviewer B. A posting waits for tomorrow's limit and the provider for the readings
// is removed (or its route set to none). Every run then fails to queue it, "Run now" too; that
// is only a note of a run that is not logged, since nothing else happened, and the card on
// Today shows a waiting posting, a free limit and no reason.
func TestR81BCardWithoutAReadingProvider(t *testing.T) {
	for _, c := range []struct {
		name    string
		prepare func(*env)
		want    bool // the card says why
		waiting int
	}{
		{"control: the reading goes on the next day", func(*env) {}, false, 0},
		{"control: the limit of the next day is used up", func(e *env) {
			if _, err := e.run.budget().Reserve(ctx, ClassExtract, 1, 1); err != nil {
				e.t.Fatal(err)
			}
		}, true, 1},
		{"control: the provider refuses", func(e *env) { e.run.noteProvider(ClassExtract, e.run.revision(), false, true) }, true, 1},
		{"no provider is chosen", func(e *env) {
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			if err := mgr.ClearRoute(ctx, llm.ClassBulk); err != nil {
				e.t.Fatal(err)
			}
			if _, err := mgr.Route(ctx, llm.ClassBulk); err == nil {
				e.t.Fatal(errors.New("the route is still there"))
			}
			e.run.Extract = pipeline.New(e.st, mgr)
		}, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 1, MaxRerankPerDay: 5, RerankTopK: 5})
			e.seed("2026-12-16T06:01:00Z", standardJobs()...)
			e.clock = e.clock.Add(2 * time.Minute)
			e.mustRun("fetch")
			if st := e.run.Status(ctx); st.Funnel.Candidate != 1 || st.Waiting == "" {
				t.Fatalf("first day: %+v", st)
			}
			e.clock = e.clock.Add(24 * time.Hour)
			c.prepare(e)
			rep := e.mustRun("tick")
			st := e.run.Status(ctx)
			if st.Funnel.Candidate != c.waiting {
				t.Fatalf("%d wait, want %d", st.Funnel.Candidate, c.waiting)
			}
			card := st.Waiting
			if len(rep.Notes) > 0 && strings.Contains(st.LastRun.Summary, rep.Notes[0]) {
				card += st.LastRun.Summary
			}
			if (card != "") != c.want {
				t.Errorf("%d wait, %d readings left today, the card says %q, last run %q; the run itself knew %q",
					st.Funnel.Candidate, st.Extract.Left, st.Waiting, st.LastRun.Summary, rep.Notes)
			}
		})
	}
}
