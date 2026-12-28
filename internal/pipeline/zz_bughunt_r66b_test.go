package pipeline

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Durdur" ends the calls under way and gives the waiting jobs their status back; what
// the autopilot queued goes on.
func TestR66BStopExtraction(t *testing.T) {
	gate := make(chan struct{})
	fp := &fakeLLM{fn: func(n int) (llm.Response, error) {
		if n > 1 {
			<-gate
		}
		return llm.Response{Text: goodAnswer()}, nil
	}}
	p, st := setup(t, fp)
	p.Workers = 1
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ids []int64
	for i := range 5 {
		ids = append(ids, addJob(t, st, fmt.Sprint(i), fmt.Sprint("Hemşire ", i)))
	}
	if err := p.ExtractJob(ctx, 0, ids[0]); err != nil { // done before, read again now
		t.Fatal(err)
	}
	if _, err := p.EnqueueExtraction(ctx, ids[1:4], false, store.PriorityUserBatch); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnqueueExtraction(ctx, ids[:1], false, store.PriorityBackground); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnqueueExtraction(ctx, ids[4:], false, store.PriorityAutopilot); err != nil {
		t.Fatal(err)
	}
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a call", func() bool { return p.Progress(ctx).Running == 1 })
	if pr := p.Progress(ctx); pr.Stoppable != 4 {
		t.Fatalf("setup: %+v", pr)
	}
	if err := p.Cancel(ctx); err != nil {
		t.Fatal(err)
	}
	close(gate)
	waitFor(t, "the autopilot's job", func() bool { return !p.Progress(ctx).Active })
	time.Sleep(50 * time.Millisecond)
	// Job 1 was under way: an answer that comes all the same is kept, but it never stays queued.
	want := []string{model.ExtractionDone, model.ExtractionDone, "", "", model.ExtractionDone}
	for i, id := range ids {
		j, _ := st.GetJob(ctx, id)
		if i == 1 && j.ExtractionStatus != model.ExtractionQueued {
			continue
		}
		if got := j.ExtractionStatus; got != want[i] && !(want[i] == "" && got == model.ExtractionNone) {
			t.Errorf("job %d is %q, want %q", i, got, want[i])
		}
	}
	// It can be queued again.
	if n, err := p.EnqueueExtraction(ctx, ids[1:4], false, store.PriorityUserBatch); err != nil || n != 3 {
		t.Fatalf("queued %d %v", n, err)
	}
	waitFor(t, "the second run", func() bool { return !p.Progress(ctx).Active })
	if j, _ := st.GetJob(ctx, ids[1]); j.ExtractionStatus != model.ExtractionDone {
		t.Errorf("read again: %q", j.ExtractionStatus)
	}
}

// The reason is known while the item waits for its next try, and gone when that works.
func TestR66BReasonWhileWaiting(t *testing.T) {
	fail := true
	fp := &fakeLLM{fn: func(int) (llm.Response, error) {
		if fail {
			return llm.Response{}, llm.Permanent(errors.New("boom"))
		}
		return llm.Response{Text: goodAnswer()}, nil
	}}
	p, st := setup(t, fp)
	ctx := context.Background()
	id := addJob(t, st, "1", "Hemşire")
	if _, err := p.EnqueueExtraction(ctx, []int64{id}, false, 0); err != nil {
		t.Fatal(err)
	}
	it, ok, err := st.ClaimNext(ctx, time.Now())
	if err != nil || !ok {
		t.Fatal(err)
	}
	if _, err := st.FailItem(ctx, it, "HTTP 503", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if pr := p.Progress(ctx); pr.Retrying != 1 || pr.LastError != "HTTP 503" || pr.Failed != 0 {
		t.Errorf("%+v", pr)
	}
	if e := st.RetryError(ctx, store.QueueKey(store.KindExtract, id)); e != "HTTP 503" {
		t.Errorf("job: %q", e)
	}
	fail = false
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := p.Start(runCtx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "queue", func() bool { return !p.Progress(ctx).Active })
	if pr := p.Progress(ctx); pr.Retrying != 0 || pr.LastError != "" || pr.Done != 1 {
		t.Errorf("after the retry: %+v", pr)
	}
}
