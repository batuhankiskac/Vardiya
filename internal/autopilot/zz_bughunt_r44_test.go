package autopilot

import (
	"testing"
	"time"
)

func TestR44ClockBehindOnce(t *testing.T) {
	e := newEnv(t)
	right := e.clock
	e.seed(right.Add(-24*time.Hour).UTC().Format("2006-01-02T15:04:05Z"), standardJobs()...)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	if rep := e.mustRun("tick"); rep.NewJobs != 0 {
		t.Fatalf("before: %+v", rep)
	}
	e.clock = right.AddDate(-5, 0, 0)
	if rep := e.mustRun("tick"); rep.NewJobs != 0 {
		t.Errorf("%d jobs from before the switching on were taken: %+v", rep.NewJobs, rep)
	}
	e.clock = right.Add(time.Hour)
	if s := LoadSettings(t.Context(), e.st); s.EnabledAt[:4] != right.UTC().Format("2006") {
		t.Errorf("switched on %s after the clock was put right", s.EnabledAt)
	}
}
