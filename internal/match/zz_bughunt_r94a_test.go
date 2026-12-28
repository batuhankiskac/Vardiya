package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// "Alanya, Türkiye / Uzaktan" is a job in a town of the wanted country, though the list has no Alanya.
func TestR94AUnlistedTownOrRemoteInTheWantedCountry(t *testing.T) {
	for _, tc := range []struct {
		want, loc, home string
		fail            bool
	}{
		// Controls: right today.
		{"Germany", "Berlin, Germany / Remote", "DE", false},
		{"Germany", "Kassel, Germany", "DE", false},
		{"Türkiye", "Alanya, Türkiye", "TR", false},
		{"Scotland", "Glasgow", "GB", false},
		{"Scotland", "Glasgow, UK", "GB", false},
		{"Germany", "Germany / Remote", "DE", true}, // DECISION of round 93
		{"Germany", "Kassel, Germany (Remote)", "DE", true},
		{"Kassel", "Kassel, Germany / Remote", "DE", false},
		{"Germany", "Lyon, France / Remote", "DE", true},

		{"Germany", "Kassel, Germany / Remote", "DE", false},
		{"Scotland", "Glasgow / Remote", "GB", false},
		{"Scotland", "Glasgow, UK / Remote", "GB", false},
		{"Türkiye", "Alanya, Türkiye / Uzaktan", "TR", false},
		{"United Kingdom", "Exeter, UK or Remote", "GB", false},
	} {
		p := &profile.Profile{}
		p.Basics.Country = tc.home
		p.Preferences.Cities = []string{tc.want} // RemoteOK is off
		j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever},
			sources.RawJob{SourceID: "1", URL: "https://acme.example/1", Title: "Accountant", LocationText: tc.loc})
		if v, d := checkLocation(p, j); (v == fail) != tc.fail {
			t.Errorf("wants %s, posting in %q (%s, city %q): %v %q", tc.want, tc.loc, j.Remote, j.City, v, d)
		}
	}
}
