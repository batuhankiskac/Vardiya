package autopilot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

// Anthropic answers an empty credit balance, and Gemini a wrong key,
// with HTTP 400 instead of 402/401.
func TestBughuntR11BAccountProblemHTTP400(t *testing.T) {
	const anthropicBody = `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API. Please go to Plans & Billing to upgrade or purchase credits."}}`
	const geminiBody = `[{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}]`
	for name, body := range map[string]string{"anthropic": anthropicBody, "gemini": geminiBody} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(400)
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
			e.seed("2026-12-16T06:30:00Z", standardJobs()...)
			e.mustRun("fetch")
			e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			mgr.Sleep = func(context.Context, time.Duration) error { return nil }
			var p llm.Provider = llm.NewAnthropic("fake", srv.URL, "k")
			if name != "anthropic" {
				var err error
				if p, err = llm.NewOpenAICompat("fake", name, srv.URL, "k", llm.StructSchema); err != nil {
					t.Fatal(err)
				}
			}
			mgr.Factory = fakeFactory(p)
			if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
				t.Fatal(err)
			}
			_, err := mgr.Run(ctx, llm.Task{Class: llm.ClassBulk, Name: "x"}, llm.Request{User: "hi"})
			t.Logf("fault %v, err %v", llm.FaultOf(err), err)
			e.eng.LLM = mgr
			for range 3 {
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
			}
			for _, title := range []string{"Backend Developer Intern", "Go Engineer Intern"} {
				if got := e.stage(title); got == StageSkipped {
					t.Errorf("%s dropped for good: the account was refused, not the posting (err %v)", title, err)
				}
			}
		})
	}
}
