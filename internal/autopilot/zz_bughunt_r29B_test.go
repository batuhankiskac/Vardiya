package autopilot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// A fetch can bring more postings than a week of the daily limit reads. After
// a week they are too old to be scored, so reading them is money for nothing.
func TestBughuntR29BNoExtractionForTooOldJobs(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 1, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	var jobs []model.Job
	for i := range 12 {
		jobs = append(jobs, mkJob(fmt.Sprintf("Go Backend Developer Intern %d", i), fmt.Sprintf("C%d", i), "İstanbul", model.EmploymentInternship, "software", "We use Go, PostgreSQL and Docker in our backend team."))
	}
	e.seed("2026-12-16T06:30:00Z", jobs...)
	for range 12 {
		e.mustRun("tick")
		if n := len(e.ext.calls); n > 0 {
			e.ext.complete(t, e.ext.calls[n-1]...)
		}
		e.clock = e.clock.Add(time.Minute)
		e.mustRun("tick")
		e.clock = e.clock.Add(24 * time.Hour)
	}
	var ranked int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM autopilot_jobs WHERE stage = 'ranked'`).Scan(&ranked); err != nil {
		t.Fatal(err)
	}
	if ranked < 7 || e.ext.total() != ranked {
		t.Errorf("%d postings read, %d of them scored", e.ext.total(), ranked)
	}
	if e.run.HasWork(context.Background()) {
		t.Error("postings that are too old still wait")
	}
}

// Groq answers a model it has switched off with HTTP 400.
func TestBughuntR29BRetiredModelKeepsJobs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		_, _ = w.Write([]byte("{\"error\":{\"message\":\"The model `m` has been decommissioned and is no longer supported.\",\"type\":\"invalid_request_error\",\"code\":\"model_decommissioned\"}}"))
	}))
	defer srv.Close()
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	titles := []string{"Backend Developer Intern", "Go Engineer Intern"}
	e.ext.complete(t, e.ids[titles[0]], e.ids[titles[1]])
	p, err := llm.NewOpenAICompat("fake", "groq", srv.URL, "k", llm.StructSchema)
	if err != nil {
		t.Fatal(err)
	}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = fakeFactory(p)
	e.eng.LLM = mgr
	for range 3 {
		e.clock = e.clock.Add(30 * time.Second)
		_, _ = e.run.Run(ctx, "tick")
	}
	for _, title := range titles {
		if e.stage(title) == StageSkipped {
			t.Errorf("%s dropped for good: the model is gone, the posting is fine", title)
		}
	}
}
