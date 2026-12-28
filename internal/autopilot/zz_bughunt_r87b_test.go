package autopilot

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// r87bProv answers left calls, then fails with err until left is set again.
type r87bProv struct {
	fakeProv
	left int
	err  error
}

func (p *r87bProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if p.left <= 0 {
		return llm.Response{}, p.err
	}
	p.left--
	return p.fakeProv.Complete(c, r)
}

// The provider stops answering (used-up quota, outage, no network) and is back
// the next morning. What waited for its score then must be scored, wherever in
// a batch the failure began.
func TestR87BOutageInTheMiddleOfABatch(t *testing.T) {
	for _, c := range []struct {
		name string
		left int // answers before the outage
		err  error
	}{
		{"control: outage before the first", 0, &llm.APIError{Status: 500, Message: "down"}},
		{"control: outage after one of three", 1, &llm.APIError{Status: 500, Message: "down"}},
		{"server error at the last of three", 2, &llm.APIError{Status: 500, Message: "down"}},
		{"quota at the last of three", 2, &llm.APIError{Status: 429, Message: "quota exceeded"}},
		{"no network at the last of three", 2, errors.New("dial tcp: network is unreachable")},
		{"control: empty balance at the last of three", 2, &llm.APIError{Status: 402, Message: "no credit"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := &r87bProv{left: c.left, err: c.err}
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			mgr.Sleep = func(context.Context, time.Duration) error { return nil }
			mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
			e.eng = match.NewEngine(e.st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
			e.eng.Now, e.eng.Workers = e.now, 1
			e.run.Match = e.eng
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 10, RerankTopK: 5, Notify: true})
			var jobs []model.Job
			for i := range 3 {
				jobs = append(jobs, mkJob(fmt.Sprintf("Backend Developer Intern %d", i), fmt.Sprintf("C%d", i), "İstanbul", model.EmploymentInternship, "software",
					"Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."))
			}
			e.seed("2026-12-16T06:30:00Z", jobs...)
			e.mustRun("fetch")
			for _, j := range jobs {
				e.ext.complete(t, e.ids[j.Title])
			}
			tick := func() {
				_, _ = e.run.Run(ctx, "tick")
				e.clock = e.clock.Add(15 * time.Minute)
			}
			start, lost := e.clock, time.Duration(0)
			for range 4 * 14 { // the rest of the day
				tick()
				for _, j := range jobs {
					if lost == 0 && e.stage(j.Title) == StageSkipped {
						lost = e.clock.Add(-15 * time.Minute).Sub(start)
					}
				}
			}
			var evening []string
			for _, j := range jobs {
				evening = append(evening, e.stage(j.Title))
			}
			p.left = 1000 // the next morning
			for range 4 * 10 {
				tick()
			}
			for _, j := range jobs {
				var reason string
				_ = e.st.DB().QueryRow(`SELECT reason FROM autopilot_jobs WHERE job_id = ?`, e.ids[j.Title]).Scan(&reason)
				if s := e.stage(j.Title); s != StageRanked {
					t.Errorf("%s: %s (%s) although the provider answers again; stages in the evening %v, given up %v after the first failure", j.Title, s, reason, evening, lost)
				}
			}
		})
	}
}
