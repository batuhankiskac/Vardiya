package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// From round 35: in one entry with several cities, those after a known city
// were taken for its region and their postings were excluded.
func TestBughuntR36AListOfCities(t *testing.T) {
	for _, tc := range []struct {
		home, want, city, loc string
		pass                  bool
	}{
		{"TR", "İstanbul | Yalova", "Yalova", "Yalova", true},
		{"TR", "İstanbul; Yalova", "Yalova", "Yalova", true},
		{"TR", "İstanbul, Yalova", "Yalova", "Yalova", true},
		{"TR", "Ankara, Kırıkkale, Çankırı", "Çankırı", "Çankırı(Merkez)", true},
		{"DE", "Berlin | Potsdam", "Potsdam", "Potsdam, Germany", true},
		{"TR", "İstanbul, Yalova", "Bolu", "Bolu", false},
		{"TR", "İstanbul (hibrit)", "Ankara", "Ankara (Hibrit)", false},
		{"TR", "İzmir, Türkiye", "Ankara", "Ankara, Türkiye", false},
		{"TR", "Bodrum (Muğla)", "Muğla", "Muğla", true},
		{"TR", "Stuttgart, Baden-Württemberg, Germany", "Mannheim", "Mannheim, Baden-Württemberg", false},
		{"US", "Austin, Texas", "Houston", "Houston, Texas", false},
		{"US", "Austin (Texas)", "Houston", "Houston, Texas", false},
	} {
		p := &profile.Profile{}
		p.Basics.Country = tc.home
		p.Preferences.Cities = []string{tc.want}
		if v, d := checkLocation(p, model.Job{City: tc.city, LocationText: tc.loc}); (v == pass) != tc.pass {
			t.Errorf("wants %s, job in %s (%s): %v %q", tc.want, tc.city, tc.loc, v, d)
		}
	}
}
