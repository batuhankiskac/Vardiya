package autopilot

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntAU1(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	// The provider rejects the key: a permanent error that is not the jobs' fault.
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	bad := &badProv{}
	mgr.Factory = fakeFactory(bad)
	if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	e.eng.LLM = mgr
	for range 2 {
		_, _ = e.run.Run(ctx, "tick")
	}
	t.Logf("provider calls: %d", bad.calls)
	for _, title := range []string{"Backend Developer Intern", "Go Engineer Intern"} {
		if got := e.stage(title); got == StageSkipped {
			t.Errorf("%s dropped for good after %d provider calls in total", title, bad.calls)
		}
	}
}

type badProv struct {
	fakeProv
	calls int
}

func (b *badProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	b.calls++
	return llm.Response{}, llm.Permanent(errors.New("401 invalid api key"))
}

func fakeFactory(p llm.Provider) func(model.ProviderConfig, string) (llm.Provider, error) {
	return func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
}
