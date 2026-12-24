package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// From round 36: the work mode behind a preferred city counted as a place, so
// "İstanbul - hibrit" let the hybrid jobs of every other city through.
func TestBughuntR37AWorkModeIsNoPlace(t *testing.T) {
	for _, tc := range []struct {
		want, city, loc string
		pass            bool
	}{
		{"İstanbul - hibrit", "Ankara", "Ankara (Hibrit)", false},
		{"İstanbul, Hybrid", "Ankara", "Ankara, Hybrid", false},
		{"İstanbul / Uzaktan", "Ankara", "Ankara / Haftada 2 gün uzaktan", false},
		{"Hibrit - İstanbul", "Ankara", "Ankara (Hibrit)", false},
		{"İstanbul - hibrit", "İstanbul", "İstanbul (Hibrit)", true},
		{"Hibrit - İstanbul", "İstanbul", "İstanbul", true},
		{"İstanbul - Yalova", "Yalova", "Yalova", true},
		{"Gebze / uzaktan", "Gebze", "Gebze", true},
	} {
		p := &profile.Profile{}
		p.Preferences.Cities = []string{tc.want}
		if v, d := checkLocation(p, model.Job{City: tc.city, LocationText: tc.loc, Remote: model.RemoteHybrid}); (v == pass) != tc.pass {
			t.Errorf("wants %s, job in %s (%s): %v %q", tc.want, tc.city, tc.loc, v, d)
		}
	}
}
