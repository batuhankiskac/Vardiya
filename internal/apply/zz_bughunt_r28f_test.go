package apply

import (
	"context"
	"strings"
	"testing"
)

// A motivation note the user cleared must not come back with the rewrite.
func TestBughuntR28FClearedLetterNote(t *testing.T) {
	ctx := context.Background()
	r := okRunner()
	e, id := newEngine(t, r)
	v, err := e.Generate(ctx, id, "en", "I love Berlin", nil)
	if err != nil || v.Letter.Note != "I love Berlin" {
		t.Fatalf("note after generation = %+v, %v", v, err)
	}
	if v, err = e.Regenerate(ctx, id, "letter", "I love Ankara", nil); err != nil || v.Letter.Note != "I love Ankara" {
		t.Fatalf("a new note was not used: %+v, %v", v, err)
	}
	if v, err = e.Regenerate(ctx, id, "letter", "", nil); err != nil {
		t.Fatal(err)
	}
	if v.Letter.Note != "" || strings.Contains(r.users["apply_letter"], "Ankara") {
		t.Errorf("the cleared note was used again: note %q", v.Letter.Note)
	}
}

// Removing or reordering bullets is an edit that a regeneration would lose.
func TestBughuntR28FSelectionEdited(t *testing.T) {
	ctx := context.Background()
	e, id := newEngine(t, okRunner())
	v, err := e.Generate(ctx, id, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var all []BulletEdit
	for _, b := range v.Bullets {
		all = append(all, BulletEdit{FactID: b.FactID, Text: b.Text})
	}
	if len(all) != 2 {
		t.Fatalf("bullets = %+v", all)
	}
	save := func(ed []BulletEdit) bool {
		t.Helper()
		v, err := e.SaveCV(ctx, id, ed)
		if err != nil {
			t.Fatal(err)
		}
		return v.Selection.Edited
	}
	if save(all) {
		t.Error("saving the same bullets counts as an edit")
	}
	if !save([]BulletEdit{all[1], all[0]}) {
		t.Error("a new order is not an edit")
	}
	if v, err = e.Regenerate(ctx, id, "cv", "", nil); err != nil || v.Selection.Edited {
		t.Fatalf("a new CV starts unedited: %+v, %v", v, err)
	}
	if !save(all[:1]) {
		t.Error("a removed bullet is not an edit")
	}
}
