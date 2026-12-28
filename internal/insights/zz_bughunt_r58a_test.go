package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A licence for a motorcycle, a machine or a boat is no driving licence, however it is written.
func TestR58ALicencesThatAreNoCarLicence(t *testing.T) {
	for _, c := range []struct {
		name    string
		missing bool
	}{
		{"B sınıfı ehliyet", false},       // control
		{"Araç ehliyeti", false},          // control
		{"Kamyon ehliyeti", false},        // control
		{"Motosiklet ehliyeti", true},     // control
		{"İş makinesi ehliyeti", true},    // control
		{"Amatör denizci ehliyeti", true}, // control
		{"Motor ehliyeti", true},
		{"İş makinası ehliyeti", true},
		{"İstif makinası ehliyeti", true},
		{"Transpalet ehliyeti", true},
		{"Kaptan ehliyeti", true},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{Name: c.name}}
		if got := r56aMissing(p, "Ehliyet"); got != c.missing {
			t.Errorf("licence %q, posting asks for Ehliyet: missing = %v, want %v", c.name, got, c.missing)
		}
	}
}
