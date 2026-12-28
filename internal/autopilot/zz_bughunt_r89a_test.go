package autopilot

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r89aJob(title, text string) model.Job {
	return mkJob(title, "Co "+title, "İstanbul", model.EmploymentInternship, "software", text)
}

const r89aText = "Go ve PostgreSQL ile REST servisleri geliştirecek stajyer aranıyor. Go bilmek şart."

// r89aAnswer is r53bAnswer that refuses a posting without a text, as the pipeline does.
func r89aAnswer(t *testing.T, e *env, bad int64) {
	t.Helper()
	if _, err := e.st.DB().Exec(`UPDATE jobs SET extraction_status = 'failed' WHERE extraction_status = 'queued' AND description_text = ''`); err != nil {
		t.Fatal(err)
	}
	r53bAnswer(t, e, bad)
}

// One posting makes the provider fail; the titles of an alert mail stand before it in the
// queue. While a pause runs its turn comes again for every title, instead of the next posting's.
func TestR89ATitlesBeforeAFaultyPosting(t *testing.T) {
	for _, titles := range []int{0, 20} {
		t.Run(fmt.Sprint(titles, " titles"), func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
			for i := range titles {
				e.seed("2026-12-16T06:00:00Z", r89aJob(fmt.Sprintf("Go Backend Intern M%d", i), ""))
			}
			e.seed("2026-12-16T06:00:00Z", r89aJob("Go Backend Intern Faulty", r89aText))
			bad := e.ids["Go Backend Intern Faulty"]
			tick := func() {
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
				r89aAnswer(t, e, bad)
			}
			for range 10 {
				tick()
			}
			e.seed(model.FormatTime(e.clock), r89aJob("Go Backend Intern Good", r89aText))
			start := e.clock
			for range 6 * 120 { // six hours
				tick()
				if s := e.stage("Go Backend Intern Good"); s != StageCandidate && s != "(none)" {
					t.Logf("read after %v", e.clock.Sub(start))
					return
				}
			}
			t.Errorf("not read within six hours: %q, %d calls", e.stage("Go Backend Intern Good"), len(e.ext.calls))
		})
	}
}

// The posting that failed has left the queue; only titles are left, which are never sent.
func TestR89ACardAfterTheFailure(t *testing.T) {
	for _, c := range []struct {
		name   string
		titles int
	}{{"control: nothing left", 0}, {"a title of an alert mail left", 1}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
			for i := range c.titles {
				e.seed("2026-12-16T06:00:00Z", r89aJob(fmt.Sprintf("Go Backend Intern M%d", i), ""))
			}
			e.seed("2026-12-16T06:00:00Z", r89aJob("Go Backend Intern X", r89aText))
			id := e.ids["Go Backend Intern X"]
			tick := func(bad int64) {
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
				r89aAnswer(t, e, bad)
			}
			for range 4 { // one short outage
				tick(id)
			}
			if w := e.run.Status(ctx).Waiting; w != i18n.L("autopilot.waiting.provider") {
				t.Fatalf("control: during the outage %q", w)
			}
			if err := e.st.SetUserState(ctx, id, model.StateHidden); err != nil {
				t.Fatal(err)
			}
			for range 5 * 120 { // five hours, the provider works again
				tick(0)
			}
			if st := e.run.Status(ctx); st.Waiting != "" {
				t.Errorf("five hours later, %d candidates, %d calls: %q", st.Funnel.Candidate, len(e.ext.calls), st.Waiting)
			}
		})
	}
}

// The provider scored a posting in the morning and has been down since: no posting is to blame.
func TestR89AOutageIsNotThePostings(t *testing.T) {
	for _, c := range []struct {
		name   string
		before bool
	}{{"control: down from the start", false}, {"scored one before", true}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			down := !c.before
			p := &r88aProv{down: func() bool { return down }}
			mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
			mgr.Sleep = func(context.Context, time.Duration) error { return nil }
			mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return p, nil }
			e.eng = match.NewEngine(e.st, mgr, func() (*profile.Profile, error) { return e.prof, nil })
			e.eng.Now, e.eng.Workers = e.now, 1
			e.run.Match = e.eng
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 10, RerankTopK: 5})
			tick := func(n int) {
				for range n {
					_, _ = e.run.Run(ctx, "tick")
					e.clock = e.clock.Add(5 * time.Minute)
				}
			}
			add := func(title string) {
				e.seed(model.FormatTime(e.clock), r89aJob(title, r89aText))
				tick(1)
				e.ext.complete(t, e.ids[title])
				tick(1)
			}
			if c.before {
				add("Go Backend Intern One")
				if s := e.stage("Go Backend Intern One"); s != StageRanked {
					t.Fatalf("control: %q", s)
				}
			}
			down = true
			add("Go Backend Intern Two")
			for h := range 12 {
				tick(12)
				if w := e.run.Status(ctx).Waiting; !strings.Contains(w, i18n.L("autopilot.waiting.provider")) {
					t.Errorf("after %d h of an outage the card says %q", h+1, w)
					return
				}
			}
		})
	}
}
