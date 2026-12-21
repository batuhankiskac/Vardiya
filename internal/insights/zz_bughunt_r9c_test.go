package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestBughuntR9CAliasOverTwoGroups(t *testing.T) {
	p := &profile.Profile{Skills: []profile.SkillGroup{{Name: "Web", Items: []profile.Skill{{ID: "s1", Name: "HTML/CSS", Aliases: []string{"HTML", "CSS"}}}}}}
	n := NewNormalizer(ProfileGroups(p)...)
	rep := Demand([]store.InsightRow{{ID: 1, SkillsRequired: []string{"CSS3"}}, {ID: 2, SkillsRequired: []string{"CSS"}}}, n, ProfileSkills(p, n), time.Now())
	for _, s := range rep.Missing {
		t.Errorf("profile has CSS, but %q is reported as missing (%d posting)", s.Name, s.Count)
	}
	for _, s := range rep.Skills {
		if s.Name == "HTML" {
			t.Errorf("no posting asks for HTML, but the report counts it %d time(s)", s.Count)
		}
	}
}

func TestBughuntR9CCommaInParentheses(t *testing.T) {
	var got []string
	for _, c := range NewNormalizer().Canon("Python (pandas, numpy)") {
		got = append(got, c.Display)
	}
	for _, g := range got {
		if g == "numpy)" {
			t.Errorf("skills %q: stray bracket", got)
		}
	}
}
