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

// r96bReady is an app whose postings are read and wait for their score. The provider
// answers with err (nil: normally).
func r96bReady(t *testing.T) (*env, *llm.Manager, *r87bProv) {
	e := newEnv(t)
	p := &r87bProv{left: 1000}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
	e.eng = match.NewEngine(e.st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
	e.eng.Now, e.eng.Workers = e.now, 1
	e.run.Match = e.eng
	e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 10, RerankTopK: 5})
	j := mkJob("Backend Developer Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart.")
	e.seed("2026-12-16T06:30:00Z", j)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids[j.Title])
	return e, mgr, p
}

const r96bTitle = "Backend Developer Intern"

// Without a provider for scoring nobody refused a key: the card has to say that none is chosen,
// as it does for reading (R81B-3).
func TestR96BCardWithoutAScoringProvider(t *testing.T) {
	refused := i18n.L("autopilot.waiting.provider")
	t.Run("control: the provider refuses the key", func(t *testing.T) {
		e, _, p := r96bReady(t)
		p.left, p.err = 0, &llm.APIError{Status: 401, Message: "bad key"}
		e.mustRun("tick")
		if st := e.run.Status(ctx); st.Waiting != refused || st.Funnel.Ready != 1 {
			t.Errorf("card %q, %d ready", st.Waiting, st.Funnel.Ready)
		}
	})
	t.Run("no provider is chosen", func(t *testing.T) {
		e, mgr, _ := r96bReady(t)
		if err := mgr.ClearRoute(ctx, llm.ClassBulk); err != nil {
			t.Fatal(err)
		}
		e.mustRun("tick")
		st := e.run.Status(ctx)
		if st.Funnel.Ready != 1 {
			t.Fatalf("%d ready", st.Funnel.Ready)
		}
		if st.Waiting == "" || strings.Contains(st.Waiting, refused) {
			t.Errorf("no provider is chosen, the card says %q", st.Waiting)
		}
	})
}

// The user puts right what the autopilot waits for in Settings: the next tick goes on.
func TestR96BGoesOnAfterTheProviderIsPutRight(t *testing.T) {
	for _, c := range []struct {
		name   string
		broken func(*testing.T, *llm.Manager, *r87bProv)
		fixed  func(*testing.T, *env, *llm.Manager, *r87bProv)
		want   string
	}{
		{"control: nothing was put right", func(t *testing.T, m *llm.Manager, p *r87bProv) {
			p.left, p.err = 0, &llm.APIError{Status: 401, Message: "bad key"}
		}, func(*testing.T, *env, *llm.Manager, *r87bProv) {}, StageReady},
		{"control: Run now after a new key", func(t *testing.T, m *llm.Manager, p *r87bProv) {
			p.left, p.err = 0, &llm.APIError{Status: 401, Message: "bad key"}
		}, func(t *testing.T, e *env, m *llm.Manager, p *r87bProv) { p.left = 1000; e.mustRun("manual") }, StageRanked},
		{"a provider is chosen", func(t *testing.T, m *llm.Manager, p *r87bProv) {
			if err := m.ClearRoute(ctx, llm.ClassBulk); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, e *env, m *llm.Manager, p *r87bProv) {
			if err := m.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
				t.Fatal(err)
			}
		}, StageRanked},
		{"another model is chosen", func(t *testing.T, m *llm.Manager, p *r87bProv) {
			p.left, p.err = 0, &llm.APIError{Status: 404, Message: "model does not exist"}
		}, func(t *testing.T, e *env, m *llm.Manager, p *r87bProv) {
			p.left = 1000
			if err := m.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "good"}); err != nil {
				t.Fatal(err)
			}
		}, StageRanked},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, m, p := r96bReady(t)
			c.broken(t, m, p)
			for range 60 { // the pause has grown to its longest
				e.mustRun("tick")
				e.clock = e.clock.Add(2 * time.Minute)
			}
			c.fixed(t, e, m, p)
			waited := time.Duration(0)
			for ; waited < 2*time.Minute; waited += 30 * time.Second {
				e.mustRun("tick")
				e.clock = e.clock.Add(30 * time.Second)
			}
			if s := e.stage(r96bTitle); s != c.want {
				for ; e.stage(r96bTitle) != c.want && waited < 2*time.Hour; waited += 30 * time.Second {
					e.mustRun("tick")
					e.clock = e.clock.Add(30 * time.Second)
				}
				t.Errorf("%s two minutes after Settings were put right; it went on after %v", s, waited)
			}
		})
	}
}
