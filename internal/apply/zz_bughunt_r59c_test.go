// file: internal/apply/zz_bughunt_r59c_test.go
package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r59cProv struct {
	calls   int
	answers []string
}

func (p *r59cProv) ID() string         { return "fake" }
func (p *r59cProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (p *r59cProv) NativeSchema() bool { return true }
func (p *r59cProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (p *r59cProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	a := p.answers[min(p.calls, len(p.answers)-1)]
	p.calls++
	return llm.Response{Text: a, Provider: "fake", Model: "m"}, nil
}

// A check that left a bullet out is kept in the cache: the same bullets are
// never checked again.
func TestR59CIncompleteCheckIsNotKept(t *testing.T) {
	const good = `{"results":[{"id":"exp.x.b1","verdict":"supported","reason":""}]}`
	for name, answers := range map[string][]string{
		"control: complete":         {good},
		"incomplete, then complete": {`{"results":[]}`, `{"results":[]}`, good},
	} {
		t.Run(name, func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			ctx := context.Background()
			if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
				t.Fatal(err)
			}
			prov := &r59cProv{answers: answers}
			m := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
			m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
			if err := m.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
				t.Fatal(err)
			}
			g := &Generator{LLM: m, Entailment: true}
			for range 4 {
				bs := []Bullet{{FactID: "exp.x.b1", Text: "Prepared shipments."}}
				if err = g.Entail(ctx, r15cProfile(t, "Sevkiyat hazırladı.", ""), bs); err == nil {
					break
				}
			}
			if err != nil {
				t.Errorf("four tries, the model was asked %d time(s): %v", prov.calls, err)
			}
		})
	}
}
