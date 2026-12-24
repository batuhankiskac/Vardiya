package autopilot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r10aProv struct {
	fakeProv
	bad int
}

func (p *r10aProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if strings.Contains(r.User, "Title: Backend Developer Intern") {
		p.bad++
		return llm.Response{}, &llm.APIError{Status: 504, Message: "timeout"}
	}
	return p.fakeProv.Complete(c, r)
}

// One posting always times out in the scoring call.
func TestBughuntR10APoisonRerankHasNoLimit(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	p := &r10aProv{}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(p)
	mgr.MaxAttempts = 1
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	e.eng.LLM = mgr
	for range 12 * 120 { // twelve hours
		e.clock = e.clock.Add(30 * time.Second)
		_, _ = e.run.Run(ctx, "tick")
	}
	s := e.run.Status(ctx)
	if p.bad > 15 {
		t.Errorf("one posting was sent %d times in 12 h (limit 15 a day, counted %d), stage %q, status %q, other posting %q", p.bad, s.Rerank.Used, e.stage("Backend Developer Intern"), s.Waiting, e.stage("Go Engineer Intern"))
	}
}
