package match

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r13bSlow struct{ started chan struct{} }

func (s r13bSlow) Run(ctx context.Context, _ llm.Task, _ llm.Request) (llm.Response, error) {
	select {
	case s.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

// The inbox shows progress and a Stop button for every active run, also for
// the one the autopilot started. Stop must end that one too.
func TestBughuntR13BStopDuringAutopilotRun(t *testing.T) {
	e := newEnv(t)
	started := make(chan struct{}, 1)
	e.eng.LLM = r13bSlow{started}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = e.eng.RunExclusive(ctx, RunRequest{IDs: e.ids[:3], Limit: 3})
	}()
	<-started
	if !e.eng.Progress().Active {
		t.Fatal("setup: no active run")
	}
	e.eng.Cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Stop has no effect on a run started by the autopilot")
		quit()
		<-done
	}
}
