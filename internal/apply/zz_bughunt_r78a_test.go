package apply

import (
	"context"
	"testing"
)

// Round 78, reviewer A. From R77B-4: a letter written without a note has WrittenFrom "", which
// setNote also reads as "not changed yet". So the first autosave of a note half typed or
// mistyped becomes "the note the text was written from" for good, and the warning about a
// figure nobody confirmed is gone though the note is empty or corrected again.
func TestR78ANoteNeverUsedIsNoGround(t *testing.T) {
	const invented = "I led a team of 14 nurses."
	for _, c := range []struct {
		name  string
		from  string   // the note the letter was written from
		saves []string // what the autosave stores after that
		want  bool     // the figure 14 is flagged
	}{
		{"typed and deleted", "", []string{"I led a team of 14", ""}, true},
		{"typed wrong and corrected", "", []string{"I led a team of 14", "I led a team of 4"}, true},
		// controls
		{"control: no note", "", nil, true},
		{"control: the note says it now", "", []string{"I led a team of 14"}, false},
		{"control: written from it, deleted since", "I led a team of 14", []string{"I", ""}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, nil)
			ctx := context.Background()
			if _, err := e.GenerateLocal(ctx, id, "en", ""); err != nil {
				t.Fatal(err)
			}
			_, _, a, err := e.load(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			a.Letter = Letter{Text: invented, FactIDs: []string{}, Note: c.from, ProfileVersion: a.ProfileVersion}
			if _, err := e.save(ctx, a); err != nil {
				t.Fatal(err)
			}
			v, err := e.Get(ctx, id)
			for _, n := range c.saves {
				if v, err = e.SaveNote(ctx, id, n); err != nil {
					t.Fatal(err)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			got := false
			for _, f := range v.LetterFlags {
				got = got || f.Kind == FlagNumber
			}
			if got != c.want {
				t.Errorf("the 14 of the letter is flagged: %v, want %v (note %q, written from %q): %+v", got, c.want, v.Letter.Note, v.Letter.WrittenFrom, v.LetterFlags)
			}
		})
	}
}
