package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// A plan stored before "English" got its alias group is still found.
func TestR56PlanOfAnOlderKey(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.PutPlan(ctx, store.PlanRow{SkillKey: "english", Skill: "English", Plan: `{}`, Saved: true}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st}
	if p, err := e.GetPlan(ctx, NewNormalizer().Key("English")); err != nil || p == nil || p.SkillKey != "english" {
		t.Errorf("plan = %+v, %v", p, err)
	}
	if p, _ := e.GetPlan(ctx, NewNormalizer().Key("German")); p != nil { // control
		t.Errorf("German has the plan of %s", p.Skill)
	}
}
