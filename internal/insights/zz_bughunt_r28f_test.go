package insights

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type slowRunner struct {
	fakeRunner
	n atomic.Int32
}

func (s *slowRunner) Run(ctx context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	s.n.Add(1)
	time.Sleep(150 * time.Millisecond)
	f := fakeRunner{answer: s.answer}
	return f.Run(ctx, t, req)
}

// Asking twice for the plan of one skill while the first request still runs
// must cost one call.
func TestBughuntR28FPlanOnce(t *testing.T) {
	r := &slowRunner{fakeRunner: fakeRunner{answer: planJSON}}
	e := newEngine(t, r)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p, err := e.GeneratePlan(context.Background(), "Kubernetes", 7, nil, false); err != nil || p == nil {
				t.Errorf("plan = %v, %v", p, err)
			}
		}()
	}
	wg.Wait()
	if n := r.n.Load(); n != 1 {
		t.Errorf("%d paid calls for one plan", n)
	}
}
