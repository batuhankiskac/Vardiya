// file: internal/insights/zz_bughunt_r51a_test.go
package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A motorcycle or tractor licence proves no car licence, however its class is written.
func TestR51MotorcycleClassWithAWord(t *testing.T) {
	for class, want := range map[string]bool{
		"B": true, "A2, B": true, "Full UK": true, "B sınıfı": true, "A2": false, "A1/A2": false, // controls
		"A2 sınıfı": false, "A sınıfı": false, "Class A": false, "A2 (motosiklet)": false, "A1 veya A2": false, "F (traktör)": false,
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{ID: "l1", Name: "Sürücü belgesi", Class: class}}
		profile.Normalize(p)
		n := NewNormalizer(ProfileGroups(p)...)
		have, got := ProfileSkills(p, n), false
		for _, k := range n.Canon("Sürücü belgesi") {
			got = got || len(have[k.Key]) > 0
		}
		if got != want {
			t.Errorf("class %q proves a car licence: %v, want %v (%v)", class, got, want, have)
		}
	}
}
