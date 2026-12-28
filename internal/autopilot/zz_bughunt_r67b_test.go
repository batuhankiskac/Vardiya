package autopilot

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// R67B: the profile is corrected a day later (Ankara too); the waiting jobs of
// this week that only the old profile excluded must get their chance.
func TestBughuntR67BProfileFixed(t *testing.T) {
	jobs := func() []model.Job {
		return []model.Job{
			mkJob("Go Intern Ankara", "Eps", "Ankara", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste."),
			mkJob("Go Intern Izmir", "Zeta", "İzmir", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste."),
			mkJob("Go Intern Istanbul", "Beta", "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste."),
		}
	}
	for _, c := range []struct {
		name string
		edit bool
		wait time.Duration
		want bool
	}{
		{"fixed after a day", true, 24 * time.Hour, true},
		{"control: profile unchanged", false, 24 * time.Hour, false},
		{"control: fixed after two weeks", true, 14 * 24 * time.Hour, false},
	} {
		e := newEnv(t)
		e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
		e.seed("2026-12-16T06:30:00Z", jobs()...)
		e.mustRun("fetch")
		if e.stage("Go Intern Ankara") != StageSkipped || e.stage("Go Intern Istanbul") != StageExtracting {
			t.Fatalf("%s: setup: %s %s", c.name, e.stage("Go Intern Ankara"), e.stage("Go Intern Istanbul"))
		}
		e.clock = e.clock.Add(c.wait)
		if c.edit {
			p := *e.prof
			p.Preferences.Cities = append(append([]string{}, p.Preferences.Cities...), "Ankara")
			if profile.MatchVersion(&p) == profile.MatchVersion(e.prof) {
				t.Fatal("same version")
			}
			e.prof = &p
		}
		hasWork := e.run.HasWork(ctx)
		e.mustRun("manual")
		if got := e.stage("Go Intern Ankara") != StageSkipped; got != c.want {
			t.Errorf("%s: Ankara job back in the funnel = %v, want %v (stage %s, HasWork %v)", c.name, got, c.want, e.stage("Go Intern Ankara"), hasWork)
		}
		if e.stage("Go Intern Izmir") != StageSkipped {
			t.Errorf("%s: control Izmir: %s", c.name, e.stage("Go Intern Izmir"))
		}
	}
}
