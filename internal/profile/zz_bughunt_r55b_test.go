// file: internal/profile/zz_bughunt_r55b_test.go
package profile

import (
	"strings"
	"testing"
)

// PR-14 kept the other nameless entries; a skill is still dropped without a word.
func TestR55BNamelessSkillIsKept(t *testing.T) {
	p := New()
	p.Skills = []SkillGroup{{Name: "Ofis", Items: []Skill{
		{ID: "skill.excel", Name: "Excel", Level: "advanced"},
		{ID: "skill.logo", Name: "", Level: "advanced", Aliases: []string{"Logo Tiger", "Logo Go"}},
		{}, // control: an empty row may go
	}}}
	p.Certifications = []Certification{{ID: "cert.a", Issuer: "Kızılay"}} // control
	Normalize(p)
	errs := ""
	for _, is := range Validate(p) {
		if is.Severity == SevError {
			errs += is.Path + " "
		}
	}
	if len(p.Certifications) != 1 || !strings.Contains(errs, "certifications[0].name") {
		t.Fatalf("control: certificate without a name: %+v, errors %q", p.Certifications, errs)
	}
	if n := len(p.Skills[0].Items); n != 2 || !strings.Contains(errs, "skills[0]") {
		t.Errorf("skill with level and 2 aliases whose name was cleared: %d of 2 skills left, errors %q", n, errs)
	}
}
