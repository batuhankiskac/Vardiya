// file: internal/autopilot/zz_bughunt_r53b_test.go
package autopilot

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r53bAnswer plays the pipeline between two ticks: every queued reading ends,
// that of bad with an error of the provider (504, empty answer).
func r53bAnswer(t *testing.T, e *env, bad int64) {
	t.Helper()
	rows, err := e.st.DB().Query(`SELECT id FROM jobs WHERE extraction_status = 'queued'`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if id == bad {
			if err := e.st.SetExtractionProviderFailed(ctx, id, "timeout", store.ProviderDown); err != nil {
				t.Fatal(err)
			}
		} else {
			e.ext.complete(t, id)
		}
	}
}

// One posting whose reading always fails at the provider, while the provider
// answers for every other one: it must be given up like in the scoring (AU-9).
func TestR53BPoisonExtractionHasNoLimit(t *testing.T) {
	for _, c := range []struct {
		name   string
		poison bool
		want   int // most readings of the posting in one day
	}{
		{"control: the posting can be read", false, 1},
		{"its reading always fails", true, 15},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
			e.seed("2026-12-16T06:00:00Z", standardJobs()[0])
			id, bad := e.ids["Backend Developer Intern"], int64(0)
			if c.poison {
				bad = id
			}
			for i := range 14 * 120 { // 14 hours of ticks, a new posting every half hour
				if i%60 == 0 {
					e.seed(model.FormatTime(e.clock), mkJob(fmt.Sprintf("Go Intern %d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
				}
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
				r53bAnswer(t, e, bad)
			}
			asked, others := 0, 0
			for _, call := range e.ext.calls {
				for _, x := range call {
					if x == id {
						asked++
					} else {
						others++
					}
				}
			}
			if others < 20 {
				t.Fatalf("setup: the provider answered for only %d other postings", others)
			}
			if asked > c.want {
				t.Errorf("the posting was sent %d times in 14 h (want at most %d); the counter shows %d calls for %d sent, stage %q",
					asked, c.want, e.run.Status(ctx).Extract.Used, asked+others, e.stage("Backend Developer Intern"))
			}
		})
	}
}

// Stop holds the scoring for half an hour (AU-12), also while readings that were
// queued in the same run come in.
func TestR53BStopEndsWithTheNextExtraction(t *testing.T) {
	for _, c := range []struct {
		name    string
		reading bool
	}{
		{"control: nothing else is read", false},
		{"a reading ends after Stop", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
			e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
			e.mustRun("fetch")
			e.ext.complete(t, e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"])
			if c.reading {
				e.seed("2026-12-16T06:31:00Z", mkJob("Go Intern", "Zeta", "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
			}
			p := &r14aStop{stop: e.eng.Cancel}
			e.eng.LLM = p
			_, _ = e.run.Run(ctx, "tick") // queues the new posting, then scores; the user presses Stop
			if p.calls != 1 {
				t.Fatalf("setup: %d calls", p.calls)
			}
			r53bAnswer(t, e, 0)
			e.clock = e.clock.Add(30 * time.Second)
			_, _ = e.run.Run(ctx, "tick")
			if p.calls != 1 {
				t.Errorf("scoring started again 30 seconds after Stop (%d calls)", p.calls)
			}
		})
	}
}

// The scoring provider ("quality") refuses its key, the reading provider works:
// each reading that comes in ends the pause of the other provider.
func TestR53BReadingEndsPauseOfScoringProvider(t *testing.T) {
	for _, c := range []struct {
		name    string
		reading bool
	}{
		{"control: nothing else is read", false},
		{"one reading ends per tick", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, p, _ := r9aRerank(t, llm.Permanent(errors.New("401 invalid api key")))
			for i := range 60 { // half an hour
				if c.reading {
					e.seed(model.FormatTime(e.clock), mkJob(fmt.Sprintf("Go Intern %d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
				}
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
				r53bAnswer(t, e, 0)
			}
			if n := p.n.Load(); n > 6 {
				t.Errorf("the refused key was used %d times in half an hour, want at most 6 (pauses of 5, 10, 20 minutes)", n)
			}
		})
	}
}
