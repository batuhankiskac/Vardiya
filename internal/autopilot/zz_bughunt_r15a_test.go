package autopilot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type r15aRefuse struct{}

func (r15aRefuse) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	return llm.Response{}, llm.Permanent(errors.New("HTTP 401: invalid api key"))
}

// The posting has a score of an older profile; the autopilot's own call is
// refused. It was not judged: no announcement, and it is asked again later.
func TestBughuntR15AStaleScoreAnnounced(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	id := e.ids["Backend Developer Intern"]
	e.ext.complete(t, id)
	if _, err := e.st.DB().Exec(`UPDATE jobs SET match_status='ranked', match_score=95, match_profile='old', match_hash='old' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	good := e.eng.LLM
	e.eng.LLM = r15aRefuse{}
	_, _ = e.run.Run(ctx, "tick")
	if s := e.stage("Backend Developer Intern"); s != StageReady || len(e.sent) != 0 {
		t.Errorf("after a refused call: stage %q, sent %q; want ready and nothing sent", s, e.sent)
	}
	e.eng.LLM = good
	e.clock = e.clock.Add(time.Hour)
	_, _ = e.run.Run(ctx, "manual")
	if e.prov.calls != 1 {
		t.Errorf("with a working key: %d calls, want 1", e.prov.calls)
	}
}
