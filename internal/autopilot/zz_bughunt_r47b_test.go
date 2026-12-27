package autopilot

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r47QuitProv struct {
	fakeProv
	quit context.CancelFunc
}

func (q *r47QuitProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	resp, err := q.fakeProv.Complete(c, r)
	q.quit()
	return resp, err
}

// The app is quit while the last scores of the daily limit are being made. The
// next start makes them; they are paid for, so they are announced that day.
func TestBughuntR47ResumedScoresAreAnnounced(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 6, RerankTopK: 6, Notify: true})
	var jobs []model.Job
	for i := range 6 {
		j := standardJobs()[0]
		j.Title = fmt.Sprintf("Backend Developer Intern %d", i)
		j.CanonicalKey, j.SourceID, j.URL = j.Title, j.Title, "https://x/"+j.Title
		j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: j.Title, URL: j.URL}}
		jobs = append(jobs, j)
	}
	e.seed("2026-12-16T06:30:00Z", jobs...)
	e.mustRun("fetch")
	for _, j := range jobs {
		e.ext.complete(t, e.ids[j.Title])
	}
	life, quit := context.WithCancel(ctx)
	prov := &r47QuitProv{quit: quit}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(prov)
	e.eng.LLM = mgr
	_, _ = e.run.Run(life, "tick") // quit after the first answer

	if n, err := e.eng.Resume(ctx); err != nil || n == 0 { // the next start
		t.Fatalf("resume %d %v", n, err)
	}
	for i := 0; e.eng.Active() && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	var scored int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE match_status = 'ranked'`).Scan(&scored); err != nil || scored != 6 {
		t.Fatalf("%d jobs scored after the restart (%v), want 6", scored, err)
	}
	for range 5 {
		e.clock = e.clock.Add(time.Hour)
		e.mustRun("tick")
	}
	var left int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM autopilot_jobs WHERE stage = 'ready'`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 || len(e.sent) == 0 {
		t.Errorf("5 hours later %d scored jobs still wait and %d notifications were shown", left, len(e.sent))
	}
}
