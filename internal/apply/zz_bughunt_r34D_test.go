package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r34Profile(role, field, skill, school string, bullets ...string) *profile.Profile {
	p := &profile.Profile{}
	p.Education = []profile.Education{{ID: "edu.a", School: school, Field: field}}
	e := profile.Experience{ID: "exp.a", Role: role, Company: "Yıldız Şirketi"}
	for i, b := range bullets {
		e.Bullets = append(e.Bullets, profile.Bullet{ID: "exp.a.b" + string(rune('1'+i)), Text: b})
	}
	p.Experience = []profile.Experience{e}
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", Items: []profile.Skill{{ID: "skill.a", Name: skill}, {ID: "skill.b", Name: "SQL"}}}}
	if role == "Accountant" {
		p.Skills[0].Name = "Skills"
	}
	return p
}

// A package in the language the profile is written in has no labels to translate;
// a technology name (SQL) never counts.
func TestBughuntR34DOwnLanguageLabels(t *testing.T) {
	tr := r34Profile("Hemşire", "Hemşirelik", "Hasta takibi", "Ege Üniversitesi", "Yoğun bakımda günde 6 hastanın takibini yaptı.")
	en := r34Profile("Accountant", "Economics", "Tax returns", "Boğaziçi University", "Closed the monthly books for 3 companies.")
	mixed := r34Profile("Accountant", "İktisat", "Tax returns", "Boğaziçi University", "Closed the monthly books for 3 companies.")
	short := r34Profile("Accountant", "Economics", "Tax returns", "Marmara University")
	for _, c := range []struct {
		name, lang string
		p          *profile.Profile
		want       int
	}{
		{"Turkish profile, Turkish package", "tr", tr, 0},
		{"Turkish profile, English package", "en", tr, 6},
		{"English profile, English package", "en", en, 0},
		{"English profile, Turkish package", "tr", en, 6},
		{"English profile with a Turkish field", "en", mixed, 1},
		{"no text to tell the language", "tr", short, 6},
	} {
		if got := toTranslate(c.p, c.lang); got != c.want {
			t.Errorf("%s: %d labels to translate, want %d", c.name, got, c.want)
		}
	}
}
