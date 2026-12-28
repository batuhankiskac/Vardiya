package pipeline

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 77, reviewer B. "Extract list" on a long list, then the provider refuses every
// call (key withdrawn, balance empty). Scoring stops after the first refusal; the
// extraction sends each posting that waits and marks all of them as failed.
func TestR77BExtractionStopsWhenTheProviderRefuses(t *testing.T) {
	const jobs = 60
	for _, c := range []struct {
		name   string
		status int
		msg    string
		all    bool // each posting has to be sent
	}{
		{"key refused", 401, "Incorrect API key provided", false},
		{"balance empty", 402, "Insufficient balance", false},
		{"account closed", 403, "Your account is disabled", false},
		{"control: this posting is refused", 422, "content rejected", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fp := &fakeLLM{fn: func(int) (llm.Response, error) {
				time.Sleep(2 * time.Millisecond)
				return llm.Response{}, &llm.APIError{Status: c.status, Message: c.msg}
			}}
			p, st := setup(t, fp)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var ids []int64
			for i := range jobs {
				ids = append(ids, addJob(t, st, fmt.Sprintf("j%d", i), fmt.Sprintf("Nurse %d", i)))
			}
			if n, err := p.EnqueueExtraction(ctx, ids, false, store.PriorityBackground); err != nil || n != jobs {
				t.Fatal(n, err)
			}
			if err := p.Start(ctx); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the queue to end", func() bool {
				pend, run, _, _, err := st.QueueCounts(ctx, store.KindExtract)
				return err == nil && pend+run == 0
			})
			time.Sleep(50 * time.Millisecond)
			failed := 0
			for _, id := range ids {
				if j, err := st.GetJob(ctx, id); err == nil && j.ExtractionStatus == model.ExtractionFailed {
					failed++
				}
			}
			fp.mu.Lock()
			calls := fp.calls
			fp.mu.Unlock()
			if c.all {
				if calls < jobs || failed != jobs {
					t.Errorf("%d calls, %d failed, want all %d", calls, failed, jobs)
				}
			} else if calls > 3*p.Workers {
				t.Errorf("HTTP %d: %d calls after the first refusal, %d of %d postings marked as failed", c.status, calls-1, failed, jobs)
			}
		})
	}
}
