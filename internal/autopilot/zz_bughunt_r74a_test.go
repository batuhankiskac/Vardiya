package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 74, reviewer A. An extraction the pipeline drops because the job was hidden costs
// no call, but it still counts against the daily limit, and once more when the user takes
// the hiding back.
func TestR74ADroppedExtractionKeepsItsBudget(t *testing.T) {
	const title = "Backend Developer Intern"
	for _, c := range []struct {
		name       string
		hide, undo bool
		calls      int // paid extraction calls
	}{
		{"hidden before its turn", true, false, 0},
		{"hidden, dropped and taken back", true, true, 1},
		{"control: read as usual", false, false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 5, RerankTopK: 5, Notify: true})
			e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
			id := e.ids[title]
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
				t.Fatal(err)
			}
			pipe := pipeline.New(e.st, mgr)
			e.run.Extract = pipe
			calls := 0
			// work does what a pipeline worker does with every waiting item (see handle).
			work := func() {
				for {
					it, ok, err := e.st.ClaimNextKind(ctx, e.now(), store.KindExtract)
					if err != nil || !ok {
						return
					}
					if away, _ := e.st.PutAway(ctx, id); away {
						if err := e.st.ReleaseJob(ctx, id); err != nil {
							t.Fatal(err)
						}
					} else {
						calls++
						e.ext.complete(t, id)
					}
					if err := e.st.CompleteItem(ctx, it.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			state := func(s model.UserState) {
				if err := e.st.SetUserState(ctx, id, s); err != nil {
					t.Fatal(err)
				}
			}
			e.mustRun("fetch")
			if c.hide {
				state(model.StateHidden)
			}
			work()
			if c.undo {
				state(model.StateNew)
			}
			e.mustRun("tick")
			work()
			e.mustRun("tick")
			used, err := e.run.budget().Used(ctx, ClassExtract, e.now())
			if err != nil {
				t.Fatal(err)
			}
			if calls != c.calls || used != calls {
				t.Errorf("%d calls made (want %d), %d counted against the daily limit", calls, c.calls, used)
			}
		})
	}
}
