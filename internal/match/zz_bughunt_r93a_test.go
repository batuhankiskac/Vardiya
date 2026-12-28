package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// "Kassel / Remote" fits who wants Kassel, also when the app's list has no such city.
func TestR93AUnlistedCityOrRemote(t *testing.T) {
	for _, tc := range []struct {
		want, loc, home string
		fail            bool
	}{
		// Controls: right today.
		{"Berlin", "Berlin / Remote", "DE", false},
		{"Germany", "Berlin / Remote", "DE", false},
		{"Kassel", "Kassel", "DE", false},
		{"Kassel", "Remote", "DE", true},
		{"Kassel", "Kassel (Remote)", "DE", true},
		{"Kassel", "Berlin / Remote", "DE", true},
		{"Türkiye", "Remote - Turkey", "TR", true},

		{"Kassel", "Kassel / Remote", "DE", false},
		{"Kadıköy", "Kadıköy / Uzaktan", "TR", false},
		{"Exeter", "Remote or Exeter", "GB", false},
		{"Leicester", "Leicester, UK or Remote", "GB", false},
		{"Boise", "Boise, ID or Remote", "US", false},
		{"Scotland", "Scotland / Remote", "GB", false},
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
