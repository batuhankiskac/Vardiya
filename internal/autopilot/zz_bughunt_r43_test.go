package autopilot

import (
	"testing"
	"time"
)

func TestR43SwitchedOnWithWrongClock(t *testing.T) {
	e := newEnv(t)
	right := e.clock
	e.clock = right.AddDate(1, 0, 0)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.clock = right.Add(time.Hour) // corrected
	e.mustRun("tick")
	e.clock = right.Add(48 * time.Hour)
	e.seed(e.clock.UTC().Format("2006-01-02T15:04:05Z"), standardJobs()...)
	if rep := e.mustRun("fetch"); rep.NewJobs != 5 {
		t.Errorf("new jobs = %d, want 5: %+v", rep.NewJobs, rep)
	}
}
