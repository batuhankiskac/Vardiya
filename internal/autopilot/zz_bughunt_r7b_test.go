package autopilot

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r7bSettings() Settings {
	return Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true}
}

// A rejected API key fails the whole extraction queue; the jobs must come back
// once the key is fixed (same rule as AU-1 for the rerank stage).
func TestBughuntR7BRejectedKeyDropsExtraction(t *testing.T) {
	e := newEnv(t)
	bad := &badProv{}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(bad)
	p := pipeline.New(e.st, mgr)
	p.Workers = 1
	pctx, stop := context.WithCancel(ctx)
	defer stop()
	if err := p.Start(pctx); err != nil {
		t.Fatal(err)
	}
	e.run.Extract = p
	e.enable(r7bSettings())
	e.seed("2026-12-16T06:30:00Z", standardJobs()...)
	e.mustRun("fetch")
	// The job's status is written after its queue row, so it is the sign that
	// an extraction is over.
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		var failed int
		err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE extraction_status = ?`, model.ExtractionFailed).Scan(&failed)
		if err == nil && failed == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("extraction did not finish")
		}
	}
	e.mustRun("tick")
	for _, title := range []string{"Backend Developer Intern", "Go Engineer Intern"} {
		if got := e.stage(title); got == StageSkipped {
			t.Errorf("%s dropped for good because the key was rejected", title)
		}
	}
}

// App closed for a weekend with extractions still queued.
func TestBughuntR7BQueuedOverWeekendDropped(t *testing.T) {
	e := newEnv(t)
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(e.prov)
	e.run.Extract = pipeline.New(e.st, mgr) // workers not started: the app was quit
	e.enable(r7bSettings())
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:1]...)
	e.mustRun("fetch")
	e.clock = e.clock.Add(48 * time.Hour)
	e.mustRun("start")
	pend, _, _, _, _ := e.st.QueueCounts(ctx, store.KindExtract)
	if got := e.stage("Backend Developer Intern"); got == StageSkipped {
		t.Errorf("stage = %s although its extraction is still queued (pending=%d)", got, pend)
	}
}

// Merged-away duplicates are hidden in the inbox but not on "Bugün".
func TestBughuntR7BMergedShownOnToday(t *testing.T) {
	e := newEnv(t)
	e.enable(r7bSettings())
	a, b := standardJobs()[0], standardJobs()[0]
	b.CanonicalKey, b.SourceID, b.URL, b.Company = "acme-as|x", "dup", "https://y/dup", "Acme A.Ş."
	b.Postings = []model.Posting{{Source: model.ATSLever, SourceID: "dup", URL: "https://y/dup"}}
	ids, _, err := e.st.UpsertJobs(ctx, "2026-12-16T06:30:00Z", []model.Job{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T06:31:00Z"); err != nil {
		t.Fatal(err)
	}
	rep := e.mustRun("fetch")
	if rep.NewJobs != 1 || rep.ExtractCalls != 1 {
		t.Errorf("autopilot spent budget on the merged duplicate: %+v", rep)
	}
	for _, id := range ids {
		if err := e.st.SaveMatch(ctx, id, store.MatchRecord{Status: model.MatchRanked, Score: 80, At: "2026-12-16T06:32:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	td, err := BuildToday(ctx, e.st, e.prof, e.run.Status(ctx), e.clock.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(td.Matches) != 1 || td.Since.NewJobs != 1 {
		t.Errorf("Bugün: %d matches, %d new jobs; want 1 and 1 (inbox shows one job)", len(td.Matches), td.Since.NewJobs)
	}
}

type quitProv struct {
	fakeProv
	quit context.CancelFunc
}

func (q *quitProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	resp, err := q.fakeProv.Complete(c, r)
	q.quit()
	return resp, err
}

// Quitting in the middle of a rerank refunds calls that the next start makes anyway.
func TestBughuntR7BQuitRefundsResumedCalls(t *testing.T) {
	e := newEnv(t)
	e.enable(r7bSettings())
	var jobs []model.Job
	var titles []string
	for i := range 6 {
		j := standardJobs()[0]
		j.Title = fmt.Sprintf("Backend Developer Intern %d", i)
		j.CanonicalKey, j.SourceID, j.URL = j.Title, j.Title, "https://x/"+j.Title
		j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: j.Title, URL: j.URL}}
		jobs, titles = append(jobs, j), append(titles, j.Title)
	}
	e.seed("2026-12-16T06:30:00Z", jobs...)
	e.mustRun("fetch")
	for _, x := range titles {
		e.ext.complete(t, e.ids[x])
	}
	life, quit := context.WithCancel(ctx)
	prov := &quitProv{quit: quit}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Factory = fakeFactory(prov)
	e.eng.LLM = mgr
	_, _ = e.run.Run(life, "tick")
	if n, err := e.eng.Resume(ctx); err != nil || n == 0 {
		t.Fatalf("resume %d %v", n, err)
	}
	for i := 0; e.eng.Active() && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	e.mustRun("tick")
	used, _ := e.run.budget().Used(ctx, ClassRerank, e.clock)
	// The answer that quitting cut off is asked again; only the reservation counts.
	if used < prov.fakeProv.calls-1 {
		t.Errorf("provider answered %d reranks today, budget counts %d", prov.fakeProv.calls, used)
	}
}
