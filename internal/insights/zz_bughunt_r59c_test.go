// file: internal/insights/zz_bughunt_r59c_test.go
package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r59cProfile(names ...string) *profile.Profile {
	p := profile.New()
	var items []profile.Skill
	for _, n := range names {
		items = append(items, profile.Skill{Name: n})
	}
	p.Skills = []profile.SkillGroup{{Items: items}}
	return p
}

// "C/C++" is split only when every part is in the built-in table; a skill that
// only the profile names does not count.
func TestR59CSkillsWithASlashThatTheProfileHas(t *testing.T) {
	for _, c := range []struct {
		have    []string
		skill   string
		missing bool
	}{
		{[]string{"Excel", "SQL"}, "Excel/SQL", false}, // control: both in the table
		{[]string{"C", "C++"}, "C++", false},           // control
		{[]string{"Java"}, "Java/Kotlin", true},        // control: one is lacking
		{[]string{"UX", "UI"}, "R&D", true},            // control: one name
		{[]string{"UX/UI"}, "UX/UI", false},            // control: one name in the profile
		{[]string{"C", "C++"}, "C/C++", false},
		{[]string{"Java", "Kotlin"}, "Java/Kotlin", false},
		{[]string{"Word", "Excel"}, "Word/Excel", false},
		{[]string{"Photoshop", "Illustrator"}, "Photoshop ve Illustrator", false},
	} {
		if got := r55bMissing(r59cProfile(c.have...), c.skill); got != c.missing {
			t.Errorf("profile %v, posting %q: missing = %v, want %v", c.have, c.skill, got, c.missing)
		}
	}
}

// Level words are dropped in English ("advanced Excel") but not in Turkish.
func TestR59CTurkishLevelWordsBeforeASkill(t *testing.T) {
	for _, c := range []struct {
		skill   string
		missing bool
	}{
		{"Excel", false},                 // control
		{"Advanced Excel", false},        // control
		{"Excel bilgisi", false},         // control
		{"Excel (ileri düzey)", false},   // control
		{"İleri Sürüş Teknikleri", true}, // control: part of a name
		{"Temel Yaşam Desteği", true},    // control: part of a name
		{"İleri düzey Excel", false},
		{"İleri seviye Excel", false},
		{"İyi derecede Excel", false},
		{"İyi derecede Excel bilgisi", false},
		{"Excel kullanımı", false},
	} {
		if got := r55bMissing(r59cProfile("Excel"), c.skill); got != c.missing {
			t.Errorf("profile Excel, posting %q: missing = %v, want %v", c.skill, got, c.missing)
		}
	}
}

// Learning a skill and adding it to the profile with an alias changes its key:
// the saved plan is paid again, and regenerating it leaves the old one behind.
func TestR59CSavedPlanIsFoundAfterAnAliasInTheProfile(t *testing.T) {
	for name, c := range map[string]struct {
		item  *profile.Skill
		force bool
		calls int
	}{
		"control: opened, profile unchanged":      {nil, false, 1},
		"control: regenerated, profile unchanged": {nil, true, 2},
		"control: skill without alias":            {&profile.Skill{Name: "Tableau"}, true, 2},
		"opened after an alias":                   {&profile.Skill{Name: "Tableau Desktop", Aliases: []string{"Tableau"}}, false, 1},
		"regenerated after an alias":              {&profile.Skill{Name: "Tableau Desktop", Aliases: []string{"Tableau"}}, true, 2},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := &fakeRunner{answer: planJSON}
			e := newEngine(t, f)
			p, err := e.GeneratePlan(ctx, "Tableau", 3, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.SetSaved(ctx, p.SkillKey, true); err != nil {
				t.Fatal(err)
			}
			if _, err := e.SetTaskDone(ctx, p.SkillKey, "w1t1", true); err != nil {
				t.Fatal(err)
			}
			if c.item != nil {
				prof := profile.New()
				prof.Skills = []profile.SkillGroup{{Items: []profile.Skill{*c.item}}}
				e.Profile = func() (*profile.Profile, error) { return prof, nil }
			}
			got, err := e.GeneratePlan(ctx, p.Skill, 3, nil, c.force)
			if err != nil {
				t.Fatal(err)
			}
			list, err := e.ListPlans(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Saved || f.calls != c.calls || len(list) != 1 || list[0].SkillKey != got.SkillKey || (len(got.Done) == 1) == c.force {
				t.Errorf("shown plan: key %q saved %v ticked %v; %d paid calls, want %d; saved list %+v", got.SkillKey, got.Saved, got.Done, f.calls, c.calls, list)
			}
		})
	}
}
