package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 67, reviewer A: random queueing, stops, failures and restarts (no finding). At the
// end nothing is left "queued", no cancel function is left, and what the autopilot queued
// was read or failed.
func TestR67ARandomStops(t *testing.T) {
	for seed := int64(0); seed < 12; seed++ {
		r := rand.New(rand.NewSource(seed))
		fp := &fakeLLM{fn: func(n int) (llm.Response, error) {
			time.Sleep(time.Duration(n%4) * time.Millisecond)
			if n%5 == 0 {
				return llm.Response{}, llm.Permanent(errors.New("boom"))
			}
			return llm.Response{Text: goodAnswer()}, nil
		}}
		p, st := setup(t, fp)
		p.RetryDelay = time.Millisecond
		root := context.Background()
		var ids []int64
		for i := range 16 {
			ids = append(ids, addJob(t, st, fmt.Sprint(i), fmt.Sprint("Hemşire ", i)))
		}
		ctx, stop := context.WithCancel(root)
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
		auto := map[int64]bool{}
		for range 40 {
			switch at := r.Intn(14); r.Intn(6) {
			case 0, 1:
				_, _ = p.EnqueueExtraction(root, ids[at:at+2], false, store.PriorityUserBatch)
			case 2:
				if n, _ := p.EnqueueExtraction(root, ids[at:at+1], false, store.PriorityAutopilot); n == 1 {
					auto[ids[at]] = true
				}
			case 3, 4:
				if err := p.Cancel(root); err != nil {
					t.Fatal(err)
				}
			case 5:
				time.Sleep(time.Duration(r.Intn(4)) * time.Millisecond)
			}
		}
		if err := p.Cancel(root); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the queue", func() bool { return !p.Progress(root).Active })
		waitFor(t, "the workers", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return len(p.running) == 0 && len(p.cur) == 0 })
		for i, id := range ids {
			j, _ := st.GetJob(root, id)
			if j.ExtractionStatus == model.ExtractionQueued || auto[id] && j.ExtractionStatus == model.ExtractionNone {
				t.Errorf("seed %d: job %d is %q (autopilot %v)", seed, i, j.ExtractionStatus, auto[id])
			}
		}
		stop()
		time.Sleep(20 * time.Millisecond)
	}
}
