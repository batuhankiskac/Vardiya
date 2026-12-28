package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 75, reviewer B. The user corrects the profile while the autopilot scores
// (minutes), or while a scored job waits for the end of the quiet hours.
func TestR75BProfileChangedBeforeTheNotice(t *testing.T) {
	ankara := func(p *profile.Profile) {
		p.Preferences.Cities = []string{"Ankara"}
		p.Preferences.RemoteOK, p.Preferences.WillingToRelocate = false, false
	}
	more := func(p *profile.Profile) { p.Preferences.Cities = append([]string{"Ankara"}, p.Preferences.Cities...) }
	for _, c := range []struct {
		name   string
		quiet  bool // changed in the quiet hours; else while scoring
		change func(*profile.Profile)
		want   int
	}{
		{"another city while scoring", false, ankara, 0},
		{"another city in the quiet hours", true, ankara, 0},
		{"control: nothing changed while scoring", false, nil, 1},
		{"control: nothing changed in the quiet hours", true, nil, 1},
		{"control: one more city while scoring", false, more, 1},
		{"control: one more city in the quiet hours", true, more, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
			job := standardJobs()[0]
			e.seed("2026-12-16T06:30:00Z", job)
			change := func() {
				if c.change != nil {
					p := *e.prof
					c.change(&p)
					e.prof = &p
				}
			}
			quiet := c.quiet
			e.run.Quiet = func() bool { return quiet }
			e.mustRun("fetch")
			e.ext.complete(t, e.ids[job.Title])
			if !c.quiet {
				e.run.Match = duringMatch{e.eng, change}
			}
			e.mustRun("tick")
			if c.quiet {
				if len(e.sent) != 0 {
					t.Fatalf("sent in the quiet hours: %q", e.sent)
				}
				change()
				quiet = false
			}
			e.run.Match = e.eng
			e.mustRun("tick")
			j, err := e.st.GetJob(ctx, e.ids[job.Title])
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("filters for the present profile: %v, status %s, score %v", match.HardFilters(e.prof, j, e.clock).Failed, j.MatchStatus, j.MatchScore)
			if len(e.sent) != c.want {
				t.Errorf("%d notifications, want %d: %q", len(e.sent), c.want, e.sent)
			}
		})
	}
}
