package autopilot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// One posting makes the provider fail, the one beside it was scored; no other posting comes.
func TestR88AOneFaultyPosting(t *testing.T) {
	for _, c := range []struct {
		name   string
		faulty bool
		down   bool
	}{{"control: all answered", false, false}, {"control: provider down", false, true}, {"one faulty", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := &r88aProv{down: func() bool { return c.down }}
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			mgr.Sleep = func(context.Context, time.Duration) error { return nil }
			mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
			e.eng = match.NewEngine(e.st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
			e.eng.Now, e.eng.Workers = e.now, 1
			e.run.Match = e.eng
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 10, RerankTopK: 5, Notify: true})
			titles := []string{"Backend Developer Intern", "Backend Developer Intern 2"}
			if c.faulty {
				titles[1] = "Faulty Backend Developer Intern"
			}
			var jobs []model.Job
			for i, title := range titles {
				jobs = append(jobs, mkJob(title, string(rune('A'+i)), "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."))
			}
			e.seed("2026-12-16T06:30:00Z", jobs...)
			e.mustRun("fetch")
			for _, title := range titles {
				e.ext.complete(t, e.ids[title])
			}
			for range 4 * 24 * 3 {
				_, _ = e.run.Run(ctx, "tick")
				e.clock = e.clock.Add(15 * time.Minute)
			}
			st := e.run.Status(ctx)
			t.Logf("after 3 days: %s, %s; waiting %q; failing calls %d; counted %d", e.stage(titles[0]), e.stage(titles[1]), st.Waiting, p.bad, st.Rerank.Used)
			provider, posting := i18n.L("autopilot.waiting.provider"), i18n.L("autopilot.waiting.posting")
			if want := map[bool]string{c.down: provider, c.faulty: posting}[true]; st.Waiting != want {
				t.Errorf("status says %q", st.Waiting)
			}
		})
	}
}

type r88aProv struct {
	fakeProv
	down func() bool
	bad  int
}

func (p *r88aProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if strings.Contains(r.User, "Faulty") {
		p.bad++
		return llm.Response{}, &llm.APIError{Status: 500, Message: "boom"}
	}
	if p.down() {
		return llm.Response{}, &llm.APIError{Status: 500, Message: "down"}
	}
	return p.fakeProv.Complete(c, r)
}
