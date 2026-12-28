package autopilot

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// r88bProv answers readings itself and leaves the scores to fakeProv.
type r88bProv struct {
	fakeProv
	reads atomic.Int32
}

func (p *r88bProv) Complete(c context.Context, r llm.Request) (llm.Response, error) {
	if r.SchemaName != "job_extraction" {
		return p.fakeProv.Complete(c, r)
	}
	p.reads.Add(1)
	return llm.Response{Provider: "fake", Model: "m", Text: `{"employment_type":"internship","remote":"onsite","city":"İstanbul","country":"TR","deadline":null,
	"language":"tr","role_category":"software","seniority":"intern","skills_required":["Go"],"skills_nice":[],
	"requirements":{"class_years":null,"gpa_min":null,"graduation_window":null,"languages":[],"other":[]},
	"summary_tr":"Kısa özet.","salary_text":null,"evidence":[]}`}, nil
}

// r88bEnv is newEnv with the real pipeline: its workers, its queue, its manager.
func r88bEnv(t *testing.T) (*env, *r88bProv, *pipeline.Pipeline, func()) {
	e := newEnv(t)
	p := &r88bProv{}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
	e.eng = match.NewEngine(e.st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
	e.eng.Now, e.eng.Workers = e.now, 1
	pipe := pipeline.New(e.st, mgr)
	pipe.Now = e.now
	e.run.Match, e.run.Extract = e.eng, pipe
	run, stop := context.WithCancel(ctx)
	t.Cleanup(func() { stop(); time.Sleep(50 * time.Millisecond) })
	if err := pipe.Start(run); err != nil {
		t.Fatal(err)
	}
	idle := func() {
		t.Helper()
		for range 600 {
			if !pipe.Progress(ctx).Active {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the queue does not come to rest")
	}
	return e, p, pipe, idle
}

// A posting without a text (an alert mail names only title and employer; the detail page of
// a board failed once) cannot be read: the pipeline refuses it without a call. It must not
// use up the daily limit, and it is no longer without a text when the page is fetched later.
func TestBughuntR88BPostingWithoutText(t *testing.T) {
	const text = "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."
	for _, c := range []struct {
		name  string
		first string
	}{{"control: text from the start", text}, {"text with the next fetch", ""}} {
		t.Run(c.name, func(t *testing.T) {
			e, p, _, idle := r88bEnv(t)
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 5, RerankTopK: 5, Notify: true})
			const title = "Backend Developer Intern"
			job := func(text string) model.Job {
				return mkJob(title, "Acme", "İstanbul", model.EmploymentInternship, "software", text)
			}
			e.seed("2026-12-16T06:30:00Z", job(c.first))
			tick := func() {
				e.clock = e.clock.Add(5 * time.Minute)
				e.mustRun("tick")
				idle()
			}
			tick()
			tick()
			if used, _ := e.run.budget().Used(ctx, ClassExtract, e.now()); used != int(p.reads.Load()) {
				t.Errorf("%d readings counted against the daily limit, %d calls were made", used, p.reads.Load())
			}
			e.clock = e.clock.Add(time.Hour)
			e.seed(model.FormatTime(e.now()), job(text)) // the next fetch brings the text
			for range 4 {
				tick()
			}
			if s := e.stage(title); s != StageRanked || len(e.sent) != 1 {
				var why string
				_ = e.st.DB().QueryRow(`SELECT reason FROM autopilot_jobs`).Scan(&why)
				t.Errorf("stage %q (%s), %d notices; want ranked and announced", s, why, len(e.sent))
			}
		})
	}
}

// Alert mails bring titles only: they leave the day's limit to the postings that can be read.
func TestBughuntR88BAlertMailsUseUpTheLimit(t *testing.T) {
	for _, alerts := range []int{0, 5} {
		t.Run(fmt.Sprint(alerts, " titles from a mail"), func(t *testing.T) {
			e, p, _, idle := r88bEnv(t)
			e.enable(Settings{MaxExtractPerDay: 5, MaxRerankPerDay: 5, RerankTopK: 5, Notify: true})
			var jobs []model.Job
			for i := range alerts {
				jobs = append(jobs, mkJob(fmt.Sprintf("Go Backend Developer Intern %d", i), fmt.Sprintf("M%d", i), "İstanbul", model.EmploymentInternship, "software", ""))
			}
			if alerts > 0 {
				e.seed("2026-12-16T06:30:00Z", jobs...)
				e.clock = e.clock.Add(35 * time.Minute)
				e.mustRun("mail")
				idle()
			}
			good := standardJobs()[0]
			e.seed("2026-12-16T07:00:00Z", good)
			for range 4 {
				e.clock = e.clock.Add(5 * time.Minute)
				e.mustRun("tick")
				idle()
			}
			if s := e.stage(good.Title); s != StageRanked {
				t.Errorf("the posting with a text is %q after %d calls; the card says %q", s, p.reads.Load(), e.run.Status(ctx).Waiting)
			}
		})
	}
}
