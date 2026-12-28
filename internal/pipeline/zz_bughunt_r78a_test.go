package pipeline

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r78aJobs(t *testing.T, st *store.Store, name string, n int) (ids []int64) {
	for i := range n {
		ids = append(ids, addJob(t, st, fmt.Sprintf("%s%d", name, i), fmt.Sprintf("Nurse %s %d", name, i)))
	}
	return
}

func r78aIdle(t *testing.T, st *store.Store) {
	waitFor(t, "the queue to end", func() bool {
		pend, run, _, _, err := st.QueueCounts(t.Context(), store.KindExtract)
		return err == nil && pend+run == 0
	})
	time.Sleep(50 * time.Millisecond)
}

// Round 78, reviewer A. From R77B-1: the balance runs out in the middle of a batch and the
// rest is dropped, but Progress has no sign of it: footer and toast say "Extraction
// finished". At 4b6177f each unread posting was counted as an error.
func TestR78ADroppedBatchIsNotFinished(t *testing.T) {
	const jobs = 40
	for _, c := range []struct {
		name   string
		status int // from the 6th call on, 0 = never
		cancel bool
	}{
		{"balance empty after five", 402, false},
		{"control: every posting is read", 0, false},
		{"control: stopped by the user", 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fp := &fakeLLM{fn: func(n int) (llm.Response, error) {
				time.Sleep(2 * time.Millisecond)
				if c.status > 0 && n > 5 {
					return llm.Response{}, &llm.APIError{Status: c.status, Message: "Insufficient balance"}
				}
				return llm.Response{Text: goodAnswer()}, nil
			}}
			p, st := setup(t, fp)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ids := r78aJobs(t, st, "j", jobs)
			if _, err := p.EnqueueExtraction(ctx, ids, false, store.PriorityBackground); err != nil {
				t.Fatal(err)
			}
			if err := p.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if c.cancel {
				if err := p.Cancel(ctx); err != nil {
					t.Fatal(err)
				}
			}
			r78aIdle(t, st)
			unread := 0
			for _, id := range ids {
				if j, err := st.GetJob(ctx, id); err == nil && j.ExtractionStatus == model.ExtractionNone {
					unread++
				}
			}
			if pr := p.Progress(ctx); (unread > 0) != pr.Stopped {
				t.Errorf("%d of %d postings were left out, the progress says stopped=%v: %d of %d done, %d errors", unread, jobs, pr.Stopped, pr.Done, pr.Total, pr.Failed)
			}
		})
	}
}

// From R77B-1: a call sent with the old key is refused after the user has stored another one
// and started a new batch: the refusal of the old key ends the new batch.
func TestR78ARefusalOfTheKeyBefore(t *testing.T) {
	const jobs = 30
	for _, c := range []struct {
		name string
		late int // answer of the call still under way with the old key
	}{
		{"refused late", 401},
		{"control: a posting refused late", 422},
	} {
		t.Run(c.name, func(t *testing.T) {
			hold := make(chan struct{})
			var fixed atomic.Bool
			fp := &fakeLLM{fn: func(n int) (llm.Response, error) {
				if n == 1 { // sent with the old key, answered late
					<-hold
					return llm.Response{}, &llm.APIError{Status: c.late, Message: "Incorrect API key provided"}
				}
				if !fixed.Load() {
					return llm.Response{}, &llm.APIError{Status: 401, Message: "Incorrect API key provided"}
				}
				time.Sleep(10 * time.Millisecond)
				return llm.Response{Text: goodAnswer()}, nil
			}}
			p, st := setup(t, fp)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if err := p.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := p.EnqueueExtraction(ctx, r78aJobs(t, st, "a", 6), false, store.PriorityBackground); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the first batch to be refused", func() bool {
				pend, run, _, failed, err := st.QueueCounts(ctx, store.KindExtract)
				return err == nil && pend == 0 && run == 1 && failed > 0
			})
			time.Sleep(50 * time.Millisecond)
			fixed.Store(true) // the user stores another key
			ids := r78aJobs(t, st, "b", jobs)
			if n, err := p.EnqueueExtraction(ctx, ids, false, store.PriorityUserBatch); err != nil || n != jobs {
				t.Fatal(n, err)
			}
			close(hold)
			r78aIdle(t, st)
			done := 0
			for _, id := range ids {
				if j, err := st.GetJob(ctx, id); err == nil && j.ExtractionStatus == model.ExtractionDone {
					done++
				}
			}
			if done != jobs {
				t.Errorf("%d of %d postings of the new batch were read", done, jobs)
			}
		})
	}
}
