// file: internal/remind/zz_bughunt_r50b_test.go
package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The tray says "Today: n reminders": a kind that is switched off sends none.
func TestR50TodayCountFollowsTheSwitches(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2027, 3, 10, 12, 0, 0, 0, loc)
	jobs := []model.TrackedJob{
		{ID: 1, Title: "Nurse", Company: "A", State: model.StateApplied, AppliedAt: model.FormatTime(now.Add(-7*24*time.Hour - time.Hour))},
		{ID: 2, Title: "Cook", Company: "B", State: model.StateSaved, Deadline: "2027-03-10T20:59:59Z"},
		{ID: 3, Title: "Driver", Company: "C", State: model.StateInterview, NextAction: "Interview", NextActionAt: model.FormatTime(now.Add(time.Hour))},
	}
	for _, c := range []struct {
		name string
		off  func(*Config)
		want int
	}{
		{"all on", func(*Config) {}, 3},
		{"follow-up off", func(c *Config) { c.FollowUp = false }, 2},
		{"deadline off", func(c *Config) { c.Deadline = false }, 2},
		{"next step off", func(c *Config) { c.Interview = false }, 2},
		{"all off", func(c *Config) { c.FollowUp, c.Deadline, c.Interview = false, false, false }, 0},
	} {
		cfg := DefaultConfig()
		c.off(&cfg)
		sent := 0
		for _, x := range CandidatesIn(jobs, now, "en") {
			if cfg.Enabled(x.Kind) {
				sent++
			}
		}
		if sent != c.want {
			t.Fatalf("%s: %d reminders sent, want %d", c.name, sent, c.want)
		}
		if n := TodayCount(jobs, now, cfg); n != c.want {
			t.Errorf("%s: tray says %d reminders today, %d are sent", c.name, n, sent)
		}
	}
}
