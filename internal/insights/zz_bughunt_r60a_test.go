// file: internal/insights/zz_bughunt_r60a_test.go
package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Two saved plans, then one umbrella skill in the profile with both as aliases.
// Making the plan of one new must not delete the other with its ticked tasks.
func TestR60ANewPlanDeletesThePlanOfAnotherSkill(t *testing.T) {
	for name, c := range map[string]struct {
		aliases []string
		regen   string
	}{
		"control: no umbrella skill":     {nil, "Qlik"},
		"control: the first is made new": {[]string{"Qlik", "Looker Studio"}, "Looker Studio"},
		"the second is made new":         {[]string{"Qlik", "Looker Studio"}, "Qlik"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			e := newEngine(t, &fakeRunner{answer: planJSON})
			for _, s := range []string{"Looker Studio", "Qlik"} {
				p, err := e.GeneratePlan(ctx, s, 3, nil, false)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := e.SetSaved(ctx, p.SkillKey, true); err != nil {
					t.Fatal(err)
				}
				if _, err := e.SetTaskDone(ctx, p.SkillKey, "w1t1", true); err != nil {
					t.Fatal(err)
				}
			}
			if c.aliases != nil {
				prof := profile.New()
				prof.Skills = []profile.SkillGroup{{Items: []profile.Skill{{Name: "Raporlama araçları", Aliases: c.aliases}}}}
				e.Profile = func() (*profile.Profile, error) { return prof, nil }
			}
			if _, err := e.GeneratePlan(ctx, c.regen, 3, nil, true); err != nil {
				t.Fatal(err)
			}
			other := map[string]string{"Qlik": "Looker Studio", "Looker Studio": "Qlik"}[c.regen]
			list, _ := e.ListPlans(ctx)
			found := false
			for _, p := range list {
				t.Logf("saved: %s (%s) ticked %v", p.Skill, p.SkillKey, p.Done)
				found = found || p.Skill == other && len(p.Done) == 1
			}
			if !found {
				t.Errorf("%s was made new; the saved plan of %s with its ticked task is gone", c.regen, other)
			}
		})
	}
}
