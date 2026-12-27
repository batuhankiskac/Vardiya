// file: internal/insights/zz_bughunt_r51c_test.go
package insights

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The plan suggests a sentence for the profile. The prompt forbids numbers in
// it, but nothing checks that: an invented result is offered as a fact.
func TestR51PlanFactHintWithoutInventedNumbers(t *testing.T) {
	const good = "Bir servisi Kubernetes'e dağıttım."
	for _, c := range []struct {
		name, hint string
		ok         bool
	}{
		{"control: no number", good, true},
		{"control: a digit in a name", "B2B satış için bir sunum hazırladım.", true},
		{"invented percentage", "Dağıtım süresini %40 azalttım.", false},
		{"invented amount", "Aylık raporla 50.000 TL tasarruf sağladım.", false},
	} {
		e := newEngine(t, &fakeRunner{answer: strings.Replace(planJSON, good, c.hint, 1)})
		p, err := e.GeneratePlan(context.Background(), "Kubernetes", 7, nil, false)
		shown := err == nil && p != nil && p.Project.FactHint == c.hint
		if shown != c.ok {
			t.Errorf("%s: hint %q shown = %v, want %v (err %v)", c.name, c.hint, shown, c.ok, err)
		}
	}
}

// profile.yaml edited outside the app: the plan made from it right now is
// fresh, and the one made before the edit is stale.
func TestR51PlanStaleFollowsProfileFile(t *testing.T) {
	ctx := context.Background()
	e := newEngine(t, &fakeRunner{answer: planJSON})
	prof := profile.New()
	e.Profile = func() (*profile.Profile, error) { return prof, nil }
	// What ProfileService.ServiceStartup stores.
	if err := e.Store.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(prof)); err != nil {
		t.Fatal(err)
	}
	old, err := e.GeneratePlan(ctx, "Kubernetes", 1, nil, false)
	if err != nil || old.Stale {
		t.Fatalf("control: plan %+v, %v", old, err)
	}
	edited := profile.New()
	edited.Skills = []profile.SkillGroup{{Name: "Office", Items: []profile.Skill{{ID: "excel", Name: "Excel"}}}}
	if profile.MatchVersion(edited) == profile.MatchVersion(prof) {
		t.Fatal("the edit does not change the version")
	}
	prof = edited
	if p, err := e.GetPlan(ctx, old.SkillKey); err != nil || !p.Stale {
		t.Errorf("plan from before the edit: stale = %v, %v; want true", p.Stale, err)
	}
	if p, err := e.GeneratePlan(ctx, "Excel", 1, nil, false); err != nil || p.Stale {
		t.Errorf("plan made after the edit: stale = %v, %v; want false", p.Stale, err)
	}
}
