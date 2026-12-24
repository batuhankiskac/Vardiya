package interview

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type iv1Provider struct{ calls int }

func (p *iv1Provider) ID() string         { return "p" }
func (p *iv1Provider) Kind() llm.Kind     { return llm.KindOpenAI }
func (p *iv1Provider) NativeSchema() bool { return true }
func (p *iv1Provider) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (p *iv1Provider) Complete(context.Context, llm.Request) (llm.Response, error) {
	p.calls++
	q := fmt.Sprintf(`{"kind":"company","text":"Neden biz %d?","why":"m","skill":"","fact_ids":[],"star":{"situation":"","task":"","action":"","result":""},"prepare":"Araştır."}`, p.calls)
	return llm.Response{Text: `{"questions":[` + strings.Repeat(q+",", 4) + q + `],"ask":[]}`, Model: "gpt-4o-mini"}, nil
}

// IV-1: "Regenerate" must ask the model again, not replay the cached reply.
func TestBughuntIV1(t *testing.T) {
	ctx := context.Background()
	e, jobID, _ := newEngine(t, &fakeRunner{})
	fp := &iv1Provider{}
	if err := e.Store.SaveProvider(ctx, model.ProviderConfig{ID: "p", Name: "Fake", Kind: "openai", Preset: "openai", Model: "gpt-4o-mini"}); err != nil {
		t.Fatal(err)
	}
	m := llm.NewManager(llm.NewDeps(e.Store), &llm.MemoryKeys{})
	m.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return fp, nil }
	if err := m.SetRoute(ctx, llm.ClassQuality, llm.Route{ProviderID: "p", Model: "gpt-4o-mini"}); err != nil {
		t.Fatal(err)
	}
	e.LLM = m
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	a, err := e.Generate(ctx, jobID, false, "en")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Generate(ctx, jobID, true, "en")
	if err != nil {
		t.Fatal(err)
	}
	if fp.calls != 2 || a.Questions[0].Text == b.Questions[0].Text {
		t.Fatalf("regenerate replayed the cache: provider calls=%d, question %q -> %q", fp.calls, a.Questions[0].Text, b.Questions[0].Text)
	}
}

type iv2Runner struct {
	n                int
	started, release chan struct{}
}

func (r *iv2Runner) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	r.n++
	text := "Eski soru"
	if r.n > 1 {
		text = "Yeni soru"
		close(r.started)
		<-r.release
	}
	raw := reply(goodQ)
	raw = strings.ReplaceAll(raw, "Neden biz?", text)
	return llm.Response{JSON: json.RawMessage(raw)}, nil
}

// IV-2: an answer saved for an old question while the prep is being
// regenerated must not be attached to a different, new question.
func TestBughuntIV2(t *testing.T) {
	ctx := context.Background()
	r := &iv2Runner{started: make(chan struct{}), release: make(chan struct{})}
	e, jobID, _ := newEngine(t, &fakeRunner{})
	e.LLM = r
	old, err := e.Generate(ctx, jobID, false, "en")
	if err != nil {
		t.Fatal(err)
	}
	genDone := make(chan error, 1)
	go func() { _, err := e.Generate(ctx, jobID, true, "en"); genDone <- err }()
	<-r.started
	saveDone := make(chan error, 1)
	go func() {
		_, err := e.SaveAnswer(ctx, jobID, old.Questions[0].ID, "eski sorunun cevabı")
		saveDone <- err
	}()
	time.Sleep(100 * time.Millisecond)
	close(r.release)
	if err := <-genDone; err != nil {
		t.Fatal(err)
	}
	saveErr := <-saveDone
	cur, err := e.Get(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	q := cur.Questions[0]
	if q.Answer != "" && q.Text != old.Questions[0].Text {
		t.Fatalf("answer written for %q is now stored under %q (save err=%v)", old.Questions[0].Text, q.Text, saveErr)
	}
}
