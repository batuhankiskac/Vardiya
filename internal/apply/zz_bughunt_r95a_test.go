package apply

import (
	"slices"
	"testing"
)

// The check of a written text looks for the capital of "Go" or "Word" one letter too far
// behind every "ß": an invented tool passes, a true one is called invented.
func TestR95ACheckBehindASharpS(t *testing.T) {
	_, lx := fixtureProfile(t)
	for _, c := range []struct {
		text, fact string
		flagged    bool
	}{
		// Controls: right today.
		{"Hauptstrasse 5: Dienste mit Go gebaut.", "Hauptstrasse 5: Dienste gebaut.", true},
		{"Hauptstrasse 5: Dienste mit Go gebaut.", "Hauptstrasse 5: Dienste mit Go gebaut.", false},
		{"Dienste mit Go gebaut.", "Hauptstrasse 5: Dienste mit Go gebaut.", false},

		{"Hauptstraße 5: Dienste mit Go gebaut.", "Hauptstraße 5: Dienste gebaut.", true},
		{"Dienste mit Go gebaut.", "Hauptstraße 5: Dienste mit Go gebaut.", false},
	} {
		fs := Check(lx, c.text, Corpus{Source: []string{c.fact}, Profile: []string{c.fact}})
		if got := slices.ContainsFunc(fs, func(f Flag) bool { return f.Kind == FlagTech && f.Term == "Go" }); got != c.flagged {
			t.Errorf("%q from %q: Go flagged %v, want %v (%s)", c.text, c.fact, got, c.flagged, kinds(fs))
		}
	}
}
