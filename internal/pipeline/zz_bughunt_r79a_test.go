package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The provider refuses while the list is still being queued, with several workers, beside items of
// the autopilot, and with one job added by hand in between: what is left out is told, nothing stays queued.
func TestR79ARefusalWhileQueueing(t *testing.T) {
	for _, c := range []struct {
		name   string
		delay  time.Duration
		auto   bool
		single bool
	}{
		{"at once", 0, false, false},
		{"after 5 ms", 5 * time.Millisecond, false, false},
		{"with the autopilot", 5 * time.Millisecond, true, false},
		{"one added by hand", 5 * time.Millisecond, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			for range 5 {
				fp := &fakeLLM{fn: func(int) (llm.Response, error) {
					time.Sleep(c.delay)
					return llm.Response{}, &llm.APIError{Status: 402, Message: "Insufficient balance"}
				}}
				p, st := setup(t, fp)
				ctx, cancel := context.WithCancel(t.Context())
				ids, autos, one := r78aJobs(t, st, "j", 60), r78aJobs(t, st, "a", 3), r78aJobs(t, st, "s", 1)
				if err := p.Start(ctx); err != nil {
					t.Fatal(err)
				}
				if c.auto {
					_, _ = p.EnqueueExtraction(ctx, autos, false, store.PriorityAutopilot)
				}
				if _, err := p.EnqueueExtraction(ctx, ids, false, store.PriorityUserBatch); err != nil {
					t.Fatal(err)
				}
				if c.single {
					_, _ = p.EnqueueExtraction(ctx, one, false, store.PriorityUserSingle)
				}
				r78aIdle(t, st)
				unread, queued := 0, 0
				for _, id := range append(ids, append(autos, one...)...) {
					j, _ := st.GetJob(ctx, id)
					if j.ExtractionStatus == model.ExtractionQueued {
						queued++
					}
				}
				for _, id := range ids {
					if j, _ := st.GetJob(ctx, id); j.ExtractionStatus == model.ExtractionNone {
						unread++
					}
				}
				pr := p.Progress(ctx)
				t.Logf("unread %d stopped %v failed %d calls", unread, pr.Stopped, pr.Failed)
				// Added after the rest had ended, the one is a batch of its own.
				if own := c.single && pr.Total == 1; queued > 0 || unread > 0 && !pr.Stopped && !own {
					t.Errorf("%d still queued, %d left out, stopped %v", queued, unread, pr.Stopped)
				}
				cancel()
			}
		})
	}
}
