package interview

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r26Prov struct {
	iv1Provider
	n atomic.Int32
}

func (p *r26Prov) Complete(context.Context, llm.Request) (llm.Response, error) {
	p.n.Add(1)
	time.Sleep(50 * time.Millisecond)
	return llm.Response{Text: `{"summary":"ok","strengths":[],"improve":[],"unsupported":[],"rubric":{"structure":3,"evidence":3,"result":3,"clarity":3,"structure_note":"","evidence_note":"","result_note":"","clarity_note":""}}`}, nil
}

func TestBughuntR26FeedbackPaidTwice(t *testing.T) {
	ctx := context.Background()
	e, id, _ := newEngine(t, &fakeRunner{answers: map[string]string{"interview_questions": reply(goodQ)}})
	pr, err := e.Generate(ctx, id, false, "en")
	if err != nil {
		t.Fatal(err)
	}
	q := pr.Questions[0].ID
	if _, err := e.SaveAnswer(ctx, id, q, "I kept the tests running."); err != nil {
		t.Fatal(err)
	}
	fp := &r26Prov{}
	_ = e.Store.SaveProvider(ctx, model.ProviderConfig{ID: "p", Name: "F", Kind: "openai", Preset: "openai", Model: "m", MaxConcurrency: 3})
	m := llm.NewManager(llm.NewDeps(e.Store), &llm.MemoryKeys{})
	m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return fp, nil }
	_ = m.SetRoute(ctx, llm.ClassQuality, llm.Route{ProviderID: "p", Model: "m"})
	e.LLM = m
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.Feedback(ctx, id, q); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := fp.n.Load(); n != 1 {
		t.Errorf("%d paid calls for the same feedback", n)
	}
}
