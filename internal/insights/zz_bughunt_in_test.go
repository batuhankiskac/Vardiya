package insights

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type bhProv struct{ calls int }

func (*bhProv) ID() string         { return "fake" }
func (*bhProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (*bhProv) NativeSchema() bool { return true }
func (*bhProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (p *bhProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	p.calls++
	return llm.Response{Text: `{"summary_tr":"Özet","weeks":[{"goal_tr":"a","tasks_tr":["b"],"resources":[]},{"goal_tr":"c","tasks_tr":["d"],"resources":[]}],
	"project":{"title_tr":"P","description_tr":"D","deliverables_tr":["x"],"fact_hint_tr":"y"}}`, Model: "m"}, nil
}

func TestBughuntIN1(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	prov := &bhProv{}
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if err := mgr.SetRoute(ctx, llm.ClassQuality, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st, LLM: mgr}
	for _, force := range []bool{false, true} {
		if _, err := e.GeneratePlan(ctx, "Excel", 3, nil, force); err != nil {
			t.Fatal(err)
		}
	}
	if prov.calls != 2 {
		t.Errorf("forced regeneration made %d provider calls in total, want 2", prov.calls)
	}
}
