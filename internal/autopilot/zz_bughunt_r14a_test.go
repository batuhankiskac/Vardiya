package autopilot

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
)

// A merge undone later: the copy must be judged like any other new posting.
func TestBughuntR14AUnmergedCopyStaysSkipped(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.mustRun("fetch")
	kept, dup := e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"]
	if err := e.st.MergeJobs(ctx, dup, kept, "2026-12-16T06:40:00Z"); err != nil {
		t.Fatal(err)
	}
	e.mustRun("tick")
	if err := e.st.UnmergeJob(ctx, dup); err != nil {
		t.Fatal(err)
	}
	e.ext.complete(t, kept, dup)
	e.mustRun("tick")
	e.mustRun("tick")
	if s := e.stage("Go Engineer Intern"); s != StageRanked {
		t.Errorf("stage after the merge was undone = %q, want ranked; notifications %q", s, e.sent)
	}
}

type r14aEmb struct{ stop func() }

func (r14aEmb) Model() string { return "x" }
func (x r14aEmb) Embed(c context.Context, _ []string) ([][]float32, error) {
	x.stop()
	return nil, c.Err()
}

// Stop while the prefilter still runs: no posting was sent to the provider.
func TestBughuntR14AStopInPrefilterSpendsBudget(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	e.eng.Embedder = func(context.Context, match.EmbeddingConfig) (match.Embedder, error) {
		return r14aEmb{e.eng.Cancel}, nil
	}
	rep, err := e.run.Run(ctx, "tick")
	if e.prov.calls != 0 {
		t.Fatalf("setup: %d calls", e.prov.calls)
	}
	if rep.RerankCalls != 0 {
		t.Errorf("rerank calls = %d (err %v), want 0: the daily budget is charged for calls never made", rep.RerankCalls, err)
	}
}

type r14aStop struct {
	stop  func()
	calls int
}

func (s *r14aStop) Run(c context.Context, _ llm.Task, _ llm.Request) (llm.Response, error) {
	s.calls++
	s.stop()
	<-c.Done()
	return llm.Response{}, c.Err()
}

// The user presses Stop; the background tick comes 30 seconds later.
func TestBughuntR14AStopLastsUntilNextTick(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	p := &r14aStop{stop: e.eng.Cancel}
	e.eng.LLM = p
	_, _ = e.run.Run(ctx, "tick")
	if p.calls != 1 {
		t.Fatalf("setup: %d calls", p.calls)
	}
	e.clock = e.clock.Add(30 * time.Second)
	if e.run.HasWork(ctx) {
		_, _ = e.run.Run(ctx, "tick")
	}
	if p.calls != 1 {
		t.Errorf("scoring started again 30 seconds after Stop (%d calls)", p.calls)
	}
}
