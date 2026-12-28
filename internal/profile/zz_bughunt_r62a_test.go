package profile

import "testing"

// The country may be written out "in Turkish or English" (CountryNamed), but half of
// the countries known in English have no Turkish name. "Kosovo" and "Kosova" as a pair.
func TestR62ACountryInTurkish(t *testing.T) {
	for _, c := range [][2]string{{"Almanya", "DE"}, {"Germany", "DE"}, {"South Korea", "KR"}, {"Australia", "AU"}, // controls
		{"Avustralya", "AU"}, {"Güney Kore", "KR"}, {"Sırbistan", "RS"}, {"Hırvatistan", "HR"}, {"Kazakistan", "KZ"}, {"İsrail", "IL"}, {"Brezilya", "BR"}} {
		p := New()
		p.Basics.Name, p.Basics.Country = "Ayşe", c[0]
		Normalize(p)
		told := false
		for _, i := range Validate(p) {
			told = told || i.Path == "basics.country"
		}
		if p.Basics.Country != c[1] || told {
			t.Errorf("%s: country %q, refused %v", c[0], p.Basics.Country, told)
		}
	}
}
