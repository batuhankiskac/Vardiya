package pipeline

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR18CFailedRereadKeepsDone(t *testing.T) {
	fail := false
	fp := &fakeLLM{fn: func(int) (llm.Response, error) {
		if fail {
			return llm.Response{}, llm.Permanent(errors.New("boom"))
		}
		return llm.Response{Text: goodAnswer()}, nil
	}}
	p, st := setup(t, fp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := addJob(t, st, "1", "Backend Developer Intern")
	if err := p.ExtractJob(ctx, 0, id); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, id); j.ExtractionStatus != model.ExtractionDone {
		t.Fatalf("setup %q", j.ExtractionStatus)
	}
	if _, err := p.EnqueueExtraction(ctx, []int64{id}, false, 0); err != nil {
		t.Fatal(err)
	}
	// Changed text misses the LLM cache, and the provider fails.
	if _, err := st.DB().Exec(`UPDATE jobs SET description_text = description_text || ' Yeni.' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	fail = true
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "queue", func() bool {
		a, b, _, _, _ := st.QueueCounts(ctx, store.KindExtract)
		return a+b == 0
	})
	j, _ := st.GetJob(ctx, id)
	if j.ExtractionStatus != model.ExtractionDone {
		t.Errorf("status %q though the extracted data is still there (city %q)", j.ExtractionStatus, j.City)
	}
}
