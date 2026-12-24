package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Boards write the official name of a city, people the everyday one: every
// posting in the user's own city was excluded.
func TestBughuntR34CEverydayCityNames(t *testing.T) {
	for _, tc := range []struct {
		want, city string
		pass       bool
	}{
		{"Afyon", "Afyonkarahisar", true}, {"Urfa", "Şanlıurfa", true}, {"Antep", "Gaziantep", true},
		{"Maraş", "Kahramanmaraş", true}, {"İzmit", "Kocaeli", true}, {"Kocaeli", "İzmit", true},
		{"Adapazarı", "Sakarya", true}, {"Antakya", "Hatay", true}, {"Frankfurt am Main", "Frankfurt", true},
		{"Antep", "Şanlıurfa", false}, {"İzmit", "İzmir", false}, {"Antakya", "Antalya", false}, {"Afyon", "Ankara", false},
	} {
		p := &profile.Profile{}
		p.Preferences.Cities = []string{tc.want}
		if v, d := checkLocation(p, model.Job{City: tc.city}); (v == pass) != tc.pass {
			t.Errorf("wants %s, job in %s: %v %q", tc.want, tc.city, v, d)
		}
	}
}

// The onboarding proposes the city of the CV, where it is often written like an
// address: every posting was excluded.
func TestBughuntR34CCityWrittenAsAddress(t *testing.T) {
	for _, tc := range []struct {
		want, city, loc string
		pass            bool
	}{
		{"Kadıköy / İstanbul", "İstanbul", "", true}, {"İzmir, Türkiye", "İzmir", "İzmir, Türkiye", true},
		{"Berlin, Germany", "Berlin", "", true}, {"Çankaya/ANKARA", "Ankara", "", true}, {"İstanbul (Avrupa)", "İstanbul", "", true},
		{"Merkez / Köln", "Cologne", "", true},
		{"İzmir, Türkiye", "Ankara", "Ankara, Türkiye", false}, {"Berlin, Germany", "Hamburg", "Hamburg, Germany", false},
		{"Berlin, DE", "Hamburg", "Hamburg, DE", false}, {"Merkez / Adana", "Konya", "Merkez, Konya", false},
		{"Kadıköy / İstanbul", "Ankara", "Çankaya, Ankara", false}, {"London, UK", "Leeds", "Leeds, UK", false},
	} {
		p := &profile.Profile{}
		p.Preferences.Cities = []string{tc.want}
		if v, d := checkLocation(p, model.Job{City: tc.city, LocationText: tc.loc}); (v == pass) != tc.pass {
			t.Errorf("wants %s, job in %s %s: %v %q", tc.want, tc.city, tc.loc, v, d)
		}
	}
}
