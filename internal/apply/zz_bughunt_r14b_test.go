package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntR14BAmbiguousKeyword(t *testing.T) {
	p := &profile.Profile{
		Basics: profile.Basics{Name: "Deniz Örnek"},
		Experience: []profile.Experience{{ID: "exp.x", Company: "Örnek AŞ", Role: "Uzman", Bullets: []profile.Bullet{
			{ID: "exp.x.b1", Text: "Prepared the go-to-market plan and express delivery reports with the R&D team in spring"},
		}}},
	}
	profile.Normalize(p)
	j := model.Job{SkillsRequired: []string{"Go", "R", "Spring", "Express", "Kubernetes"}}
	for _, k := range Keywords(p, j, "Prepared the go-to-market plan and express delivery reports with the R&D team in spring") {
		if k.Status != KWMissing {
			t.Errorf("%s: %s (facts %v), want missing", k.Term, k.Status, k.FactIDs)
		}
	}
}
