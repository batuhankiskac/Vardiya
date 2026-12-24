package autopilot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

// Same scenario as TestBughuntAU1, but through the real HTTP adapter: the
// provider answers 401.
func TestBughuntR9CRejectedKeyHTTP401(t *testing.T) { r9cStatus(t, 401) }

// An empty balance and an outage are not the postings' fault either.
func TestBughuntR9CNoBalanceHTTP402(t *testing.T) { r9cStatus(t, 402) }
func TestBughuntR9COutageHTTP503(t *testing.T)    { r9cStatus(t, 503) }

func r9cStatus(t *testing.T, code int) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"error":{"message":"provider problem"}}`))
	}))
	defer srv.Close()
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	p, err := llm.NewOpenAICompat("fake", "", srv.URL, "revoked", llm.StructSchema)
	if err != nil {
		t.Fatal(err)
	}
	mgr.Factory = fakeFactory(p)
	if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	e.eng.LLM = mgr
	for range 2 {
		_, _ = e.run.Run(ctx, "tick")
	}
	for _, title := range []string{"Backend Developer Intern", "Go Engineer Intern"} {
		if got := e.stage(title); got == StageSkipped {
			t.Errorf("%s dropped for good after HTTP %d (%d calls in total)", title, code, calls.Load())
		}
	}
}
