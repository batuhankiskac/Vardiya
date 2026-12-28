package programs

import "testing"

// R63B-6: the notes of the curated programs in both languages.
func TestR63NotesInEnglish(t *testing.T) {
	ps, err := Seed()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Notes != "" && (NotesIn("en", p) == p.Notes || NotesIn("tr", p) != p.Notes) {
			t.Errorf("%s: en %q, tr %q", p.Key, NotesIn("en", p), NotesIn("tr", p))
		}
	}
	if own := (Program{Source: SourceUser, Notes: "Youthall ay etiketi Mart."}); NotesIn("en", own) != own.Notes {
		t.Error("the user's own note was changed")
	}
}
