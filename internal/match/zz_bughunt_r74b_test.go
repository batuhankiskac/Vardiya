package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 74, reviewer B. A preference the app does not know (profile.yaml edited by
// hand; Parse accepts it, only Save refuses it) says nothing about a job.
func TestR74BUnknownPreferenceValueExcludesNothing(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	job := model.Job{Title: "Junior Developer", Seniority: "junior", EmploymentType: "full_time", RoleCategory: "software", City: "İstanbul", Country: "TR"}
	for _, c := range []struct {
		pref string
		want bool
	}{
		{"seniority_levels: [Junior]", true},
		{"seniority_levels: [entry]", true},
		{"employment_types: [full-time]", true},
		{"employment_types: [tam zamanlı]", true},
		{"role_categories: [yazılım]", true},
		// controls
		{"seniority_levels: [junior]", true},
		{"employment_types: [full_time]", true},
		{"role_categories: [software]", true},
		{"seniority_levels: [senior]", false},
		{"employment_types: [internship]", false},
		{"role_categories: [healthcare]", false},
	} {
		p, err := profile.Parse("basics: {name: A}\nskills: [{name: a, items: [{name: Go}]}]\npreferences:\n  " + c.pref + "\n")
		if err != nil {
			t.Fatalf("%s: %v", c.pref, err)
		}
		if r := HardFilters(p, job, now); r.Passed != c.want {
			t.Errorf("%s: passed = %v, want %v (%v)", c.pref, r.Passed, c.want, r.Failed)
		}
	}
}
