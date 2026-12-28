package apply

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// noRoute is the llm.Manager of a user who never chose a provider.
type noRoute struct{ t *testing.T }

func (noRoute) Route(context.Context, string) (llm.Route, error) {
	return llm.Route{}, llm.Permanent(context.Canceled)
}
func (n noRoute) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	n.t.Error("a provider was called")
	return llm.Response{}, context.Canceled
}

func TestPackageWithoutProvider(t *testing.T) {
	ctx := context.Background()
	e, jobID := newEngine(t, noRoute{t})
	v, err := e.Generate(ctx, jobID, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.BulletViews) == 0 || !slices.Contains(v.Warnings, i18n.L("apply.localCV")) {
		t.Fatalf("bullets = %d, warnings = %q", len(v.BulletViews), v.Warnings)
	}
	p, _ := e.Profile()
	idx, _ := FactIndex(p)
	for _, b := range v.BulletViews {
		if b.Text != idx[b.FactID].Text {
			t.Errorf("%s was rewritten: %q", b.FactID, b.Text)
		}
	}
	if v.FlagErrors != 0 {
		t.Errorf("the user's own words are flagged %d times", v.FlagErrors)
	}
	if _, err := e.SaveLetter(ctx, jobID, "Kendi ön yazım."); err != nil {
		t.Fatal(err)
	}
	// Building the CV again keeps the letter the user wrote.
	if v, err = e.GenerateLocal(ctx, jobID, v.Lang, ""); err != nil || v.Letter.Text != "Kendi ön yazım." {
		t.Fatalf("letter = %q, %v", v.Letter.Text, err)
	}
	if v, err = e.Regenerate(ctx, jobID, "cv", "", nil); err != nil || len(v.BulletViews) == 0 {
		t.Fatalf("regenerate: %v", err)
	}
}

// With a provider the local way is still there, and does not call it.
func TestGenerateLocalIgnoresProvider(t *testing.T) {
	r := okRunner()
	e, jobID := newEngine(t, r)
	if _, err := e.GenerateLocal(context.Background(), jobID, "tr", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestLocalCVSelection(t *testing.T) {
	p := profile.New()
	bullets := func(id, text string, n int) []profile.Bullet {
		var out []profile.Bullet
		for i := range n {
			out = append(out, profile.Bullet{ID: id + ".b" + string(rune('1'+i)), Text: text + strings.Repeat(" ek", i)})
		}
		return out
	}
	p.Experience = []profile.Experience{
		{ID: "exp.old", Role: "Garson", Company: "Kafe", Start: "2015-01", End: "2016-01", Bullets: bullets("exp.old", "Yoğun bakım hastası ventilatör", 5)},
		{ID: "exp.now", Role: "Hemşire", Company: "Hastane", Start: "2019-01", Bullets: bullets("exp.now", "Bambaşka bir konu", 2)},
		{ID: "exp.bare", Role: "Stajyer", Company: "Klinik", Start: "2014-01", End: "2014-06"},
	}
	p.Skills = []profile.SkillGroup{{Name: "B", Items: []profile.Skill{{ID: "skill.x", Name: "Excel"}, {ID: "skill.v", Name: "Ventilatör"}}}}
	sel, out := LocalCV(p, model.Job{Title: "Yoğun Bakım Hemşiresi", DescriptionText: "Ventilatör deneyimi"})
	count := func(prefix string) int {
		n := 0
		for _, id := range sel.FactIDs {
			if strings.HasPrefix(id, prefix) {
				n++
			}
		}
		return n
	}
	if count("exp.old.") != localBulletsPerItem || count("exp.now.") == 0 || !slices.Contains(sel.FactIDs, "exp.bare") {
		t.Errorf("facts = %v", sel.FactIDs)
	}
	if !slices.Equal(sel.Skills, []string{"skill.v"}) || len(sel.Dropped) != 0 {
		t.Errorf("skills = %v dropped = %v", sel.Skills, sel.Dropped)
	}
	if len(out) != len(sel.FactIDs)-1 {
		t.Errorf("bullets = %d for %v", len(out), sel.FactIDs)
	}
}
