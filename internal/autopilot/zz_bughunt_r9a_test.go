package autopilot

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// One long posting always times out (store.ProviderDown). While "failing", only
// the best candidate is asked, which is that same posting every time.
func TestBughuntR9APoisonPostingBlocksAll(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[0])
	bad := e.ids["Backend Developer Intern"]
	finish := func() { // the pipeline between two ticks
		rows, err := e.st.DB().Query(`SELECT id FROM jobs WHERE extraction_status = 'queued'`)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if id == bad {
				_ = e.st.SetExtractionProviderFailed(ctx, id, "timeout", store.ProviderDown)
			} else {
				e.ext.complete(t, id)
			}
		}
	}
	tick := func() { e.clock = e.clock.Add(30 * time.Second); e.mustRun("tick"); finish() }
	tick()
	tick() // sees the failure
	// New postings arrive; the provider answers for every one of them.
	for i := range 3 {
		e.seed("2026-12-16T06:31:00Z", mkJob(fmt.Sprintf("Go Intern %d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
	}
	for range 6 * 120 { // six hours
		tick()
	}
	asked := map[int64]int{}
	for _, c := range e.ext.calls {
		for _, id := range c {
			asked[id]++
		}
	}
	for i := range 3 {
		if id := e.ids[fmt.Sprintf("Go Intern %d", i)]; asked[id] == 0 {
			t.Errorf("Go Intern %d never extracted in 6 h (stage %s); the failing posting was asked %d times", i, e.stage(fmt.Sprintf("Go Intern %d", i)), asked[bad])
		}
	}
}

func r9aRerank(t *testing.T, err error) (*env, *r8aProv, func(llm.Provider)) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	use := func(p llm.Provider) {
		mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
		mgr.Factory = fakeFactory(p)
		mgr.Sleep = func(context.Context, time.Duration) error {
			return nil
		}
		e.eng.LLM = mgr
	}
	p := &r8aProv{err: err}
	use(p)
	return e, p, use
}

// A refused key: every 30 s one more call, counted, until the day's scoring
// limit is gone. After the key is fixed nothing is scored until tomorrow.
func TestBughuntR9ARejectedKeyEatsRerankLimit(t *testing.T) {
	e, p, use := r9aRerank(t, llm.Permanent(errors.New("401 invalid api key")))
	for range 20 { // ten minutes
		e.clock = e.clock.Add(30 * time.Second)
		_, _ = e.run.Run(ctx, "tick")
	}
	s := e.run.Status(ctx)
	use(e.prov) // the user fixes the key
	e.clock = e.clock.Add(30 * time.Second)
	rep, _ := e.run.Run(ctx, "manual")
	if rep.RerankCalls == 0 {
		t.Errorf("10 min with a refused key: %d calls, scoring limit %d/%d, status %q; with the fixed key the manual run scored %d jobs",
			p.n.Load(), s.Rerank.Used, s.Rerank.Cap, s.Waiting, rep.RerankCalls)
	}
}

// One minute of 503 drops the waiting jobs for good.
func TestBughuntR9AOutageDropsReadyJobs(t *testing.T) {
	e, _, _ := r9aRerank(t, &llm.APIError{Status: 503, Message: "overloaded"})
	for range 2 {
		e.clock = e.clock.Add(30 * time.Second)
		_, _ = e.run.Run(ctx, "tick")
	}
	for _, title := range []string{"Backend Developer Intern", "Go Engineer Intern"} {
		if got := e.stage(title); got == StageSkipped {
			t.Errorf("%s is %q after a one-minute provider outage", title, got)
		}
	}
}
