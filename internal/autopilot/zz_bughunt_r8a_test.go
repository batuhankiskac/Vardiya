package autopilot

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

type r8aProv struct {
	fakeProv
	n   atomic.Int32
	err error
}

func (p *r8aProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	p.n.Add(1)
	return llm.Response{}, p.err
}

// r8aTicks runs the 30 s loop n times against a provider that always fails and
// lets the extraction queue finish in between.
func r8aTicks(t *testing.T, e *env, p *r8aProv, n int) {
	t.Helper()
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(p)
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	pl := pipeline.New(e.st, mgr)
	pl.Workers, pl.RetryDelay = 1, time.Nanosecond
	pctx, stop := context.WithCancel(ctx)
	t.Cleanup(stop)
	if err := pl.Start(pctx); err != nil {
		t.Fatal(err)
	}
	e.run.Extract = pl
	for range n {
		e.clock = e.clock.Add(autopilotTickR8)
		if !e.run.HasWork(ctx) {
			return
		}
		e.mustRun("tick")
		for i := 0; ; i++ {
			var open int
			_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE extraction_status = 'queued'`).Scan(&open)
			if open == 0 {
				break
			}
			if i > 3000 {
				t.Fatal("extraction did not finish")
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
}

const autopilotTickR8 = 30 * time.Second

// A refused key (or a CLI over its usage limit) is asked again on every tick,
// without any limit, because the budget is given back each time.
func TestBughuntR8ARejectedKeyIsHammered(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 5, MaxRerankPerDay: 15, RerankTopK: 10})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	p := &r8aProv{err: llm.Permanent(errors.New("claude: usage limit reached"))}
	r8aTicks(t, e, p, 60) // half an hour
	var runs int
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM autopilot_runs`).Scan(&runs)
	if n := p.n.Load(); n > 10 {
		t.Errorf("30 minutes with a refused key: %d calls for 2 postings with a daily limit of 5; %d runs logged; last run: %+v",
			n, runs, e.run.Status(ctx).LastRun)
	}
}

// A provider outage spends the whole daily limit on the same posting.
func TestBughuntR8AOutageEatsDailyLimit(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[0])
	r8aTicks(t, e, &r8aProv{err: &llm.APIError{Status: 503, Message: "overloaded"}}, 45)
	if s := e.run.Status(ctx); s.Extract.Left == 0 {
		t.Errorf("one posting used all %d extractions of the day; status says %q", s.Extract.Cap, s.Waiting)
	}
}
