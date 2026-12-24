package autopilot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r12aProv struct {
	*fakeProv
	big string
	n   int
}

func (p *r12aProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if strings.Contains(r.User, p.big) {
		p.n++
		return llm.Response{}, &llm.APIError{Status: 413, Message: "Request too large ... on tokens per minute (TPM): Limit 12000, Requested 15311 ... Upgrade to Dev Tier today at https://console.groq.com/settings/billing"}
	}
	return p.fakeProv.Complete(c, r)
}

// One posting over the provider's size limit must not stop the others.
func TestBughuntR12ALargePostingBlocksAutopilot(t *testing.T) {
	for big, other := range map[string]string{"Backend Developer Intern": "Go Engineer Intern", "Go Engineer Intern": "Backend Developer Intern"} {
		e := newEnv(t)
		e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
		e.seed("2026-12-16T06:30:00Z", standardJobs()...)
		e.mustRun("fetch")
		e.ext.complete(t, e.ids[big], e.ids[other])
		prov := &r12aProv{fakeProv: e.prov, big: big}
		mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
		mgr.Sleep = func(context.Context, time.Duration) error { return nil }
		mgr.Factory = fakeFactory(prov)
		if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
			t.Fatal(err)
		}
		e.eng.LLM = mgr
		for range 48 {
			e.clock = e.clock.Add(time.Hour)
			_, _ = e.run.Run(ctx, "tick")
		}
		t.Logf("large %q: %s after %d calls; other %q: %s", big, e.stage(big), prov.n, other, e.stage(other))
		if e.stage(other) != StageRanked {
			t.Errorf("%q was never scored in 48 hours", other)
		}
		if e.stage(big) != StageSkipped {
			t.Errorf("%q was sent %d times and is still waiting", big, prov.n)
		}
	}
}
