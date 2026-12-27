// file: internal/insights/zz_bughunt_r50a_test.go
package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The class of a licence is free text: "Full" and "Manual" (UK), or two classes.
func TestR50LicenceForACar(t *testing.T) {
	for _, c := range []struct {
		name, class, skill string
		want               bool
	}{
		{"Driving licence", "B", "Driving licence", true},     // control
		{"Driving licence", "B, A2", "Driving licence", true}, // control
		{"Sürücü belgesi", "A2", "B sınıfı ehliyet", false},   // control
		{"Driving licence", "Full", "Driving licence", true},
		{"Driving licence", "Full UK", "Driving licence", true},
		{"Driving licence", "Manual", "Driving licence", true},
		{"Sürücü belgesi", "A2, B", "Sürücü belgesi", true},
		{"Sürücü belgesi", "A2 ve B", "Sürücü belgesi", true},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{ID: "l1", Name: c.name, Class: c.class}}
		profile.Normalize(p)
		n := NewNormalizer(ProfileGroups(p)...)
		have, got := ProfileSkills(p, n), false
		for _, k := range n.Canon(c.skill) {
			got = got || len(have[k.Key]) > 0
		}
		if got != c.want {
			t.Errorf("%s, class %q: proves %q = %v, want %v (%v)", c.name, c.class, c.skill, got, c.want, have)
		}
	}
}
