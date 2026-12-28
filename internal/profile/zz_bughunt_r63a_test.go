package profile

import (
	"encoding/json"
	"testing"
)

// The review offers another degree at the same school as a new entry (otherDegree);
// StillFits takes it for one added since, although the profile has not changed.
func TestR63AAnotherDegreeOfTheSameField(t *testing.T) {
	const cv = "Ege Üniversitesi, Hemşirelik, Lisans, 2019 - 2022\nEge Üniversitesi, Biyoloji, Yüksek Lisans, 2022 - 2024\n"
	const nursing = `{"school":"Ege Üniversitesi","field":"Hemşirelik","degree":"Lisans","start":"2019","end":"2022","quote":"Ege Üniversitesi, Hemşirelik, Lisans"}`
	const biology = `{"school":"Ege Üniversitesi","field":"Biyoloji","degree":"Yüksek Lisans","start":"2022","end":"2024","quote":"Ege Üniversitesi, Biyoloji, Yüksek Lisans"}`
	for _, c := range []struct {
		name string
		have Education
		cv   string
	}{
		{"control: another field", Education{School: "Ege Üniversitesi", Field: "Hemşirelik", Degree: "Ön Lisans", End: "2018"}, biology},
		{"control: both starts are known", Education{School: "Ege Üniversitesi", Field: "Hemşirelik", Degree: "Ön Lisans", Start: "2016", End: "2018"}, nursing},
		{"the profile has only the end of the first", Education{School: "Ege Üniversitesi", Field: "Hemşirelik", Degree: "Ön Lisans", End: "2018"}, nursing},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &Profile{Education: []Education{c.have}}
			Normalize(p)
			var res cvResult
			if err := json.Unmarshal([]byte(`{"education":[`+c.cv+`]}`), &res); err != nil {
				t.Fatal(err)
			}
			prop := buildProposal(p, res, cv)
			if len(prop.Changes) != 1 || prop.Changes[0].Duplicate {
				t.Fatalf("setup: not offered as new: %+v", prop)
			}
			out, err := ApplyImport(p, StillFits(p, prop.Changes)) // as ProfileService.ApplyImport
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Education) != 2 {
				t.Errorf("the accepted degree was dropped: %+v", out.Education)
			}
		})
	}
}

// The Turkish name of a country gives the code it had long ago, which no posting has.
func TestR63ACountryNamesGiveCurrentCodes(t *testing.T) {
	for name, want := range map[string]string{
		"Zimbabwe": "ZW", "Almanya": "DE", "Benin": "BJ", "Vietnam": "VN", // controls
		"Zimbabve": "ZW", "Kiribati": "KI", "Vanuatu": "VU",
	} {
		p := &Profile{}
		p.Basics.Country = name
		Normalize(p)
		if p.Basics.Country != want {
			t.Errorf("%s: stored as %q, want %q", name, p.Basics.Country, want)
		}
		for _, i := range Validate(p) {
			if i.Path == "basics.country" {
				t.Errorf("%s: %+v", name, i)
			}
		}
	}
}
