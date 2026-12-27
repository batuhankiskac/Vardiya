// file: internal/insights/zz_bughunt_r49b_test.go
package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Basic", "advanced" and "good" belong to these names. A nurse with Basic Life
// Support was shown as having Advanced Life Support.
func TestR49QualifierIsPartOfTheSkill(t *testing.T) {
	p := profile.New()
	p.Skills = []profile.SkillGroup{{Name: "Clinical", Items: []profile.Skill{{ID: "s1", Name: "Basic Life Support"}, {ID: "s2", Name: "Excel"}}}}
	n := NewNormalizer(ProfileGroups(p)...)
	rep := Demand([]store.InsightRow{
		{ID: 1, SkillsRequired: []string{"Advanced Life Support", "Advanced Excel"}},
		{ID: 2, SkillsRequired: []string{"Basic Life Support"}},
		{ID: 3, SkillsRequired: []string{"Good Manufacturing Practice"}},
	}, n, ProfileSkills(p, n), time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	got := map[string]SkillStat{}
	for _, s := range rep.Skills {
		got[s.Name] = s
	}
	if s, ok := got["Advanced Life Support"]; !ok || s.InProfile || s.Count != 1 {
		t.Errorf("Advanced Life Support must be a missing skill of one job: %+v", rep.Skills)
	}
	if _, ok := got["Good Manufacturing Practice"]; !ok {
		t.Errorf("Good Manufacturing Practice lost its name: %+v", rep.Skills)
	}
	if s := got["Excel"]; !s.InProfile || s.Count != 1 { // control
		t.Errorf("control: advanced Excel is Excel: %+v", s)
	}
}
