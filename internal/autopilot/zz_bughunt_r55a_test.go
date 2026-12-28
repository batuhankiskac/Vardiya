// file: internal/autopilot/zz_bughunt_r55a_test.go
package autopilot

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The provider reads every posting but one. With no new postings coming in
// (a weekend) that one must be given up too.
func TestR55APoisonPostingWithoutNewOnes(t *testing.T) {
	for _, c := range []struct {
		name         string
		poison, more bool
		want         int // most readings of the posting in 14 hours
	}{
		{"control: it can be read", false, false, 1},
		{"control: new postings come in", true, true, 15},
		{"no new postings", true, false, 15},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 15, RerankTopK: 10})
			e.seed("2026-12-16T06:00:00Z", standardJobs()[0])
			for i := range 4 {
				e.seed("2026-12-16T06:00:00Z", mkJob(fmt.Sprintf("Go Intern A%d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
			}
			id, bad := e.ids["Backend Developer Intern"], int64(0)
			if c.poison {
				bad = id
			}
			for i := range 14 * 120 {
				if c.more && i%240 == 0 {
					e.seed(model.FormatTime(e.clock), mkJob(fmt.Sprintf("Go Intern %d", i), fmt.Sprintf("New%d", i), "İstanbul", model.EmploymentInternship, "software", "Go bilen stajyer aranıyor."))
				}
				e.clock = e.clock.Add(30 * time.Second)
				_, _ = e.run.Run(ctx, "tick")
				r53bAnswer(t, e, bad)
			}
			asked := 0
			for _, call := range e.ext.calls {
				for _, x := range call {
					if x == id {
						asked++
					}
				}
			}
			for i := range 4 {
				if s := e.stage(fmt.Sprintf("Go Intern A%d", i)); s != StageRanked && s != StageReady {
					t.Fatalf("control: posting %d is %q", i, s)
				}
			}
			if asked > c.want {
				t.Errorf("sent %d times in 14 h (daily limit 10, counter shows %d), stage %q", asked, e.run.Status(ctx).Extract.Used, e.stage("Backend Developer Intern"))
			}
		})
	}
}
