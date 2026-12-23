package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A confirmed translation is the same skill: an English posting must not
// report it as missing.
func TestBughuntR32BTranslatedSkillIsNotMissing(t *testing.T) {
	p := profile.New()
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", Items: []profile.Skill{{ID: "s1", Name: "Yara bakımı", NameEN: "Wound care"}, {ID: "s2", Name: "Triage", NameTR: "Triyaj"}}}}
	p.Licences = []profile.Licence{{ID: "l1", Name: "Nursing licence", NameTR: "Hemşirelik lisansı"}}
	n := NewNormalizer(ProfileGroups(p)...)
	rep := Demand([]store.InsightRow{{ID: 1, SkillsRequired: []string{"Wound care", "Triyaj", "Hemşirelik lisansı", "Phlebotomy"}}, {ID: 2, SkillsRequired: []string{"Yara bakımı"}}}, n, ProfileSkills(p, n), time.Now())
	if len(rep.Missing) != 1 || rep.Missing[0].Name != "Phlebotomy" {
		t.Errorf("missing: %+v", rep.Missing)
	}
}
