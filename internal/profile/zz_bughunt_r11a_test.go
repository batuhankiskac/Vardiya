package profile

import (
	"encoding/json"
	"testing"
)

const r11aCV = `Jane Doe, Istanbul. Work experience at Acme Lojistik for many years.
Summer Intern, Acme Lojistik, 2023
Planned the routes of ten trucks
Summer Intern, Acme Lojistik, 2022
Recorded incoming invoices every day`

func r11aImport(t *testing.T, p *Profile, js string) *Profile {
	t.Helper()
	var res cvResult
	if err := json.Unmarshal([]byte(js), &res); err != nil {
		t.Fatal(err)
	}
	var acc []ImportChange
	for _, c := range buildProposal(p, res, r11aCV).Changes {
		if !c.Duplicate {
			acc = append(acc, c)
		}
	}
	out, err := ApplyImport(p, acc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Two summers in the same role: importing the same CV again must change nothing.
func TestBughuntR11ASameRoleTwice(t *testing.T) {
	js := `{"experience":[
	 {"company":"Acme Lojistik","role":"Summer Intern","type":"internship","start":"2023","quote":"Summer Intern, Acme Lojistik, 2023",
	  "bullets":[{"text":"Planned the routes of ten trucks","tech":[],"quote":"Planned the routes of ten trucks"}]},
	 {"company":"Acme Lojistik","role":"Summer Intern","type":"internship","start":"2022","quote":"Summer Intern, Acme Lojistik, 2022",
	  "bullets":[{"text":"Recorded incoming invoices every day","tech":[],"quote":"Recorded incoming invoices every day"}]}]}`
	p := r11aImport(t, r11aImport(t, New(), js), js)
	for _, e := range p.Experience {
		if len(e.Bullets) != 1 {
			t.Errorf("%s %s has bullets %v, want only its own", e.Role, e.Start, bulletLines(e.Bullets))
		}
	}
}

// The profile names the role in more detail and has the month the CV leaves out.
func TestBughuntR11ASameJobOtherDatePrecision(t *testing.T) {
	p := New()
	p.Experience = []Experience{{Company: "Acme Lojistik", Role: "Logistics Summer Intern", Start: "2022-06", End: "2022-08"}}
	Normalize(p)
	p = r11aImport(t, p, `{"experience":[{"company":"Acme Lojistik","role":"Summer Intern","type":"internship","start":"2022","quote":"Summer Intern, Acme Lojistik, 2022","bullets":[]}]}`)
	if len(p.Experience) != 1 {
		t.Errorf("the job of summer 2022 is in the profile %d times", len(p.Experience))
	}
}
