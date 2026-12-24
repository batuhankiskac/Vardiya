package apply

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r18cProv struct{ n int }

func (f *r18cProv) ID() string         { return "fake" }
func (f *r18cProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (f *r18cProv) NativeSchema() bool { return true }
func (f *r18cProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (f *r18cProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	f.n++
	return llm.Response{Text: fmt.Sprintf(`{"headline":"Version %d","about":"%s","fact_ids":["exp.atolye.b1"]}`, f.n, strings.Repeat("I write Go services. ", 12))}, nil
}

// The LinkedIn button reads "Rewrite" once a text exists: a second press must
// ask the model again.
func TestR18CLinkedInRewriteAsksAgain(t *testing.T) {
	ctx := context.Background()
	e, id := newEngine(t, okRunner())
	if _, err := e.Generate(ctx, id, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Store.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	fp := &r18cProv{}
	m := llm.NewManager(llm.NewDeps(e.Store), &llm.MemoryKeys{})
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return fp, nil }
	for _, c := range []string{llm.ClassBulk, llm.ClassQuality} {
		if err := m.SetRoute(ctx, c, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	e.LLM = m
	a, err := e.LinkedIn(ctx, id, false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.LinkedIn(ctx, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if fp.n != 2 || a.Headline == b.Headline {
		t.Errorf("rewrite replayed the cache: calls=%d %q -> %q", fp.n, a.Headline, b.Headline)
	}
}
