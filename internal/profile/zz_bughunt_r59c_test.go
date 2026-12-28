// file: internal/profile/zz_bughunt_r59c_test.go
package profile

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

// One empty answer to a CV is kept in the cache: choosing the same file again
// says "nothing found" for ever, without asking the model.
func TestR59CEmptyCVAnswerIsNotKept(t *testing.T) {
	const basics = `"basics":{"name":null,"email":null,"phone":null,"city":null,"summary":null,"military_status":null,"links":[]}`
	const rest = `"education":[],"experience":[],"projects":[],"languages":[],"certifications":[],"licences":[]`
	const empty = `{` + basics + `,` + rest + `,"skills":[]}`
	const good = `{` + basics + `,` + rest + `,"skills":[{"name":"Redis","group":null,"quote":"Redis"}]}`
	for name, answers := range map[string][]string{
		"control: good answer":          {good},
		"empty answer, then a good one": {empty, empty, good}, // the second is a possible repair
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
			if err := m.SetRoute(ctx, llm.ClassQuality, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
				t.Fatal(err)
			}
			var got ImportProposal
			for range 4 { // the user tries again
				if got, err = ProposeFromCV(ctx, m, New(), cvText); err == nil && len(got.Changes) > 0 {
					break
				}
			}
			if len(got.Changes) == 0 {
				t.Errorf("four tries, the model was asked %d time(s), nothing found: %v", prov.calls, err)
			}
			n := prov.calls
			if _, err := ProposeFromCV(ctx, m, New(), cvText); err != nil || name[0] == 'c' && prov.calls != n {
				t.Errorf("control: a good answer is not served from the cache (%d calls, %v)", prov.calls, err)
			}
		})
	}
}
