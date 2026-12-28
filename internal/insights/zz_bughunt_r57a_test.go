package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A driving licence stays one with a word more in its name.
func TestR57ALicenceNamesWithOneMoreWord(t *testing.T) {
	for _, c := range []struct {
		name, class, skill string
		missing            bool
	}{
		{"Full UK driving licence", "", "Driving licence", false},    // control
		{"B, C sınıfı ehliyet", "", "Ehliyet", false},                // control
		{"Forklift ehliyeti", "", "Ehliyet", true},                   // control
		{"Ekskavatör ehliyeti", "", "Ehliyet", true},                 // control
		{"Provisional driving licence", "", "Driving licence", true}, // control
		{"B ve C sınıfı ehliyet", "", "Ehliyet", false},
		{"Full manual driving licence", "", "Driving licence", false},
		{"B sınıfı sürücü belgesi (manuel)", "B", "Ehliyet", false},
		{"Sürücü Belgesi (Ehliyet)", "B", "Ehliyet", false},
		{"T.C. Sürücü Belgesi", "B", "Ehliyet", false},
		{"Araç ehliyeti", "B", "Ehliyet", false},
		{"Driver's License (Texas)", "C", "Driving licence", false},
		{"Irish driving licence", "B", "Driving licence", false},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{Name: c.name, Class: c.class}}
		if got := r56aMissing(p, c.skill); got != c.missing {
			t.Errorf("licence %q class %q, posting skill %q: missing = %v, want %v", c.name, c.class, c.skill, got, c.missing)
		}
	}
}
