package autopilot

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func (e *env) r94bRuns() (n int) {
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM autopilot_runs`).Scan(&n)
	return
}

// "Run now" that could do nothing says why: the note is written, but a report with
// nothing but a note counts as empty and is thrown away.
func TestBughuntR94BRunNowSaysWhyNothingHappened(t *testing.T) {
	for _, c := range []struct {
		name  string
		empty bool
	}{{"control: a filled profile", false}, {"no profile yet", true}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 5, RerankTopK: 5})
			if c.empty {
				e.prof = &profile.Profile{}
			}
			e.seed("2026-12-16T06:30:00Z", mkJob("Backend Developer Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "Go"))
			e.mustRun("manual")
			st := e.run.Status(ctx)
			said := st.Waiting
			if st.LastRun != nil {
				said += st.LastRun.Summary
			}
			if said == "" {
				t.Error("the run ended without a result and the card has nothing to say")
			}
			if c.empty && said != "" && !strings.Contains(said, i18n.L("autopilot.note.fillProfile")) {
				t.Errorf("the card says %q", said)
			}
		})
	}
	t.Run("control: ticks with nothing to do are not logged", func(t *testing.T) {
		e := newEnv(t)
		e.enable(Settings{MaxExtractPerDay: 10, MaxRerankPerDay: 5, RerankTopK: 5})
		e.mustRun("tick")
		e.mustRun("tick")
		if n := e.r94bRuns(); n != 0 {
			t.Errorf("%d rows", n)
		}
	})
}
