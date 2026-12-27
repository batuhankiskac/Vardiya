// file: internal/contract/zz_bughunt_r49a_test.go
package contract

import "testing"

func TestR49CountryListIsNoTownOfTheUSA(t *testing.T) {
	for loc, want := range map[string]string{
		"Lebanon, New Hampshire, United States": "US", // control
		"Peru, Indiana, USA":                    "US", // control
		"Turkey, Romania, Poland":               "TR", // control
		"Turkey, United States":                 "TR", // control
		"Turkey, Romania, United States":        "TR",
		"Türkiye, Almanya, USA":                 "TR",
		"Remote - Turkey, Poland, US":           "TR",
		"Canada, UK, US":                        "CA",
	} {
		if _, cc := ResolvePlace(loc, "", ""); cc != want {
			t.Errorf("%q: %q, want %q", loc, cc, want)
		}
	}
}
