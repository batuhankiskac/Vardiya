package match

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func nurse() *profile.Profile {
	p := profile.New()
	p.Preferences.TargetRoles = []string{"Yoğun Bakım Hemşiresi", "Hemşire"}
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", Items: []profile.Skill{
		{ID: "skill.vent", Name: "Mekanik ventilatör", Aliases: []string{"Ventilatör"}},
		{ID: "skill.hbys", Name: "HBYS"},
	}}}
	return p
}

func TestLocalFit(t *testing.T) {
	icu := model.Job{Title: "Yoğun Bakım Hemşiresi", RoleCategory: "healthcare", DescriptionText: "Ventilatör deneyimi ve HBYS kullanımı"}
	ward := model.Job{Title: "Poliklinik Hemşiresi", RoleCategory: "healthcare", DescriptionText: "Hasta karşılama"}
	books := model.Job{Title: "Muhasebe Uzmanı", RoleCategory: "finance-accounting", DescriptionText: "Logo ve e-fatura"}
	a, skills := LocalFit(nurse(), icu)
	b, _ := LocalFit(nurse(), ward)
	c, none := LocalFit(nurse(), books)
	if a != 80 || b != 60 || c != 0 {
		t.Errorf("fits = %d %d %d, want 80 60 0", a, b, c)
	}
	if !slices.Equal(skills, []string{"Mekanik ventilatör", "HBYS"}) || none == nil || len(none) != 0 {
		t.Errorf("skills = %v / %v", skills, none)
	}
}

// Without target roles the user's own jobs say what fits; an empty profile fits nothing.
func TestLocalFitWithoutTargets(t *testing.T) {
	j := model.Job{Title: "Hemşire", RoleCategory: "healthcare"}
	p := profile.New()
	if s, _ := LocalFit(p, j); s != 0 {
		t.Errorf("empty profile: %d", s)
	}
	p.Experience = []profile.Experience{{ID: "exp.a", Role: "Servis Hemşiresi"}}
	if s, _ := LocalFit(p, j); s < localFieldPoints {
		t.Errorf("experience only: %d", s)
	}
	if len(p.Preferences.TargetRoles) != 0 {
		t.Error("the profile was changed")
	}
}
