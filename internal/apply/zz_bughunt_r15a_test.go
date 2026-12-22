package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r15prof(skills []string, text string, tech ...string) *profile.Profile {
	p := &profile.Profile{Basics: profile.Basics{Name: "Deniz Örnek"},
		Experience: []profile.Experience{{ID: "exp.x", Company: "Örnek AŞ", Role: "Engineer", Bullets: []profile.Bullet{{ID: "exp.x.b1", Text: text, Tech: tech}}}}}
	g := profile.SkillGroup{Name: "Skills"}
	for _, s := range skills {
		g.Items = append(g.Items, profile.Skill{Name: s})
	}
	if len(skills) > 0 {
		p.Skills = []profile.SkillGroup{g}
	}
	profile.Normalize(p)
	return p
}

// A text that repeats "R&D" from its own source fact.
func TestBughuntR15ARandDClaim(t *testing.T) {
	src := "Prepared weekly reports with the R&D team"
	p := r15prof(nil, src)
	for _, f := range Check(NewLexicon(p), "Prepared reports for the R&D team", Corpus{Source: []string{src}, Profile: []string{src}}) {
		t.Errorf("%+v", f)
	}
}

func TestBughuntR15ARandDSpaced(t *testing.T) {
	src := "Prepared weekly reports with the R & D team"
	for _, k := range Keywords(r15prof(nil, src), model.Job{SkillsRequired: []string{"R"}}, src) {
		if k.Status != KWMissing {
			t.Errorf("%+v", k)
		}
	}
}

func TestBughuntR15ALowerTech(t *testing.T) {
	src := "Built payment services"
	for _, k := range Keywords(r15prof(nil, src, "go", "spring", "docker"), model.Job{SkillsRequired: []string{"Go", "Spring", "Docker"}}, src+" go spring docker") {
		if k.Status != KWShown {
			t.Errorf("tech list: %+v", k)
		}
	}
	for _, k := range Keywords(r15prof([]string{"spring boot", "go (golang)", "r, python"}, src), model.Job{SkillsRequired: []string{"Spring", "Go", "R"}}, src) {
		if k.Status == KWMissing {
			t.Errorf("skills: %+v", k)
		}
	}
}
