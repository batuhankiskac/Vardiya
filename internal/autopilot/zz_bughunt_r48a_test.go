package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The user scores a new job by hand while autopilot still waits for its details.
// The details then show that a hard filter excludes it.
func TestBughuntR48ScoredJobStillMeetsTheFilters(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 6, RerankTopK: 6, Notify: true})
	const title = "Backend Developer Intern"
	e.seed("2026-12-16T06:30:00Z", standardJobs()[0])
	e.mustRun("fetch")
	id := e.ids[title]
	if got := e.stage(title); got != StageExtracting {
		t.Fatalf("stage %q", got)
	}
	if r, err := e.eng.RunExclusive(ctx, match.RunRequest{IDs: []int64{id}, Limit: 1}); err != nil || r.Ranked != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if err := e.st.ApplyExtraction(ctx, id, store.Patch{Summary: "özet", Requirements: model.Requirements{ClassYears: "1. sınıf"}}, "2026-12-16T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	j, err := e.st.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if f := match.HardFilters(e.prof, j, e.clock); f.Passed {
		t.Fatal("the test needs a job that the filters exclude")
	}
	e.mustRun("tick")
	if got := e.stage(title); got != StageSkipped || len(e.sent) > 0 {
		t.Errorf("stage %q, %d notifications %v; the filters exclude the job", got, len(e.sent), e.sent)
	}
}
