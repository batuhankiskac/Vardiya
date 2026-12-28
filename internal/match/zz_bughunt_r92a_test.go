package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// The wanted place may be a country or a region: "Istanbul / Remote" is in Türkiye.
func TestR92AWantedCountryOrRemote(t *testing.T) {
	for _, tc := range []struct {
		want, loc, home string
		fail            bool
	}{
		// Controls: right today.
		{"İstanbul", "İstanbul / Remote", "TR", false},
		{"Türkiye", "İstanbul", "TR", false},
		{"Scotland", "Edinburgh", "GB", false},
		{"Türkiye", "Remote - Turkey", "TR", true},
		{"Türkiye", "İstanbul (Uzaktan)", "TR", true},
		{"Türkiye", "Berlin / Remote", "TR", true},

		{"Türkiye", "İstanbul / Remote", "TR", false},
		{"Germany", "Berlin or Remote", "DE", false},
		{"Scotland", "Edinburgh / Remote", "GB", false},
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
