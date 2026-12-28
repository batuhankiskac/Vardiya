package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A posting that names the wanted city beside "remote" can be done in that city.
func TestBughuntR91BWantedCityOrRemote(t *testing.T) {
	for _, tc := range []struct {
		loc  string
		hint model.Remote
		fail bool
	}{
		{"İstanbul / Remote", "", false},
		{"Istanbul or Remote", "", false},
		{"Istanbul, Turkey; Remote - Turkey", "", false},
		{"Istanbul (Remote possible)", "", false},
		// Controls: right today.
		{"İstanbul", "", false},
		{"İstanbul (Hibrit / Uzaktan)", "", false},
		{"Ankara, İzmir, İstanbul", "", false},
		{"Remote", "", true},
		{"İstanbul (Uzaktan)", "", true},
		{"Istanbul, Turkey (Remote)", "", true},
		{"Remote - Turkey", "", true},
		{"İstanbul", model.RemoteRemote, true},
		{"Ankara / Remote", "", true},
		{"Ankara", "", true},
	} {
		p := &profile.Profile{}
		p.Basics.Country = "TR"
		p.Preferences.Cities = []string{"İstanbul"} // RemoteOK is off
		j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever},
			sources.RawJob{SourceID: "1", URL: "https://acme.example/1", Title: "Accountant", LocationText: tc.loc, RemoteHint: tc.hint})
		if v, d := checkLocation(p, j); (v == fail) != tc.fail {
			t.Errorf("wants İstanbul, posting in %q (%s, city %q): %v %q", tc.loc, j.Remote, j.City, v, d)
		}
	}
}

// Who may still learn a language is not asked to know it.
func TestBughuntR91BLanguageToBeLearnt(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "İngilizce", Level: "C1"}}}
	p.Basics.Country = "TR"
	for _, c := range []struct {
		req  string
		fail bool
	}{
		{"willingness to learn German", false},
		{"Almanca öğrenmeye istekli", false},
		{"German not essential", false},
		// Controls: right today.
		{"German is a plus", false},
		{"Almanca (şart değil)", false},
		{"İngilizce (iyi)", false},
		{"Almanca (iyi)", true},
		{"German B2", true},
	} {
		if v, why := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}); (v == fail) != c.fail {
			t.Errorf("%q: %v %q", c.req, v, why)
		}
	}
}
