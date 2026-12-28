package apply

import "testing"

// Round 77: the note is saved by itself. The letter was not edited by that, and what it
// took from the note before still has its ground.
func TestR77BNoteSavedAlone(t *testing.T) {
	l := Letter{Text: "I grew up beside this hospital.", Note: "I grew up beside this hospital"}
	for _, n := range []string{"I", ""} { // two autosaves
		l.setNote(n)
	}
	if l.Note != "" || l.WrittenFrom != "I grew up beside this hospital" || l.Edited {
		t.Errorf("after the note was cleared: %+v", l)
	}
	same := Letter{Note: "a"}
	if same.setNote("a"); same.WrittenFrom != "" {
		t.Errorf("an unchanged note: %+v", same)
	}
}
