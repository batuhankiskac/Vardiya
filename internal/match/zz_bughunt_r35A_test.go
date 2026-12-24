package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// From round 34: the region behind a city ("Austin, Texas") let the postings of
// the whole region through. Other ways to write the own city still excluded it.
func TestBughuntR35APreferredCityAndRegion(t *testing.T) {
	for _, tc := range []struct {
		home, want, city, loc string
		pass                  bool
	}{
		{"US", "Austin, Texas", "Houston", "Houston, Texas", false},
		{"US", "Houston, Texas", "Dallas", "Dallas, Texas", false},
		{"US", "Houston, Texas", "Houston", "Houston, TX", true},
		{"US", "Los Angeles, California", "San Francisco", "San Francisco, California, United States", false},
		{"US", "New York, NY", "New York", "New York City, NY", true},
		{"DE", "Bonn, Nordrhein-Westfalen", "Cologne", "Köln, Nordrhein-Westfalen", false},
		{"DE", "Bonn, Nordrhein-Westfalen", "Bonn", "Bonn", true},
		{"GB", "Leeds, West Yorkshire", "Bradford", "Bradford, West Yorkshire", false},
		{"ES", "Madrid, España", "Barcelona", "Barcelona, España", false},
		{"", "Stuttgart, Baden-Württemberg, Germany", "Mannheim", "Mannheim, Baden-Württemberg", false},
		{"", "Berlin or remote", "Berlin", "", true},
		{"", "Berlin or remote", "Hamburg", "", false},
		{"", "İstanbul (hibrit)", "Ankara", "Ankara (Hibrit)", false},
		{"", "İstanbul (hibrit)", "İstanbul", "", true},
		{"", "Kadıköy-İstanbul", "İstanbul", "", true},
		{"", "Kadıköy – İstanbul", "İstanbul", "", true},
		{"", "Kadıköy İstanbul", "İstanbul", "", true},
		{"", "İstanbul Anadolu Yakası", "İstanbul", "", true},
		{"", "Kadıköy İstanbul", "Ankara", "", false},
		{"", "Bodrum - Muğla", "Muğla", "", true},
		{"", "Bodrum, Muğla", "Muğla", "", true},
		{"", "Bodrum, Muğla, Türkiye", "Muğla", "", true},
		{"DE", "Bodrum, Muğla, Türkiye", "Muğla", "", true},
		{"", "Antakya, Hatay", "Hatay", "", true},
		{"", "Merkez, Bolu", "Bolu", "", true},
		{"", "Merkez, Bolu", "Aydın", "Merkez, Aydın", false},
		{"", "Kocaeli / Gebze", "Gebze", "", true},
		{"", "Kadıköy", "İstanbul", "", false},
		{"NL", "Haarlem / Leiden", "Leiden", "", true},
	} {
		p := &profile.Profile{}
		p.Basics.Country = tc.home
		p.Preferences.Cities = []string{tc.want}
		if v, d := checkLocation(p, model.Job{City: tc.city, LocationText: tc.loc}); (v == pass) != tc.pass {
			t.Errorf("wants %s, job in %s (%s): %v %q", tc.want, tc.city, tc.loc, v, d)
		}
	}
}
