package profile

import (
	"encoding/json"
	"testing"
)

const r10bCV = `Jane Doe, Istanbul. Work experience at Acme Lojistik for many years.
Senior Accountant, Acme Lojistik, 2022 - 2024
Prepared the yearly budget of the group
Accountant, Acme Lojistik, 2020 - 2022
Recorded incoming invoices every day`

func r10bResult(t *testing.T) cvResult {
	var res cvResult
	if err := json.Unmarshal([]byte(`{"experience":[
	 {"company":"Acme Lojistik","role":"Senior Accountant","type":"full_time","start":"2022","end":"2024","quote":"Senior Accountant, Acme Lojistik, 2022 - 2024",
	  "bullets":[{"text":"Prepared the yearly budget of the group","tech":[],"quote":"Prepared the yearly budget of the group"}]},
	 {"company":"Acme Lojistik","role":"Accountant","type":"full_time","start":"2020","end":"2022","quote":"Accountant, Acme Lojistik, 2020 - 2022",
	  "bullets":[{"text":"Recorded incoming invoices every day","tech":[],"quote":"Recorded incoming invoices every day"}]}]}`), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func r10bAccept(t *testing.T, p *Profile) *Profile {
	var acc []ImportChange
	for _, c := range buildProposal(p, r10bResult(t), r10bCV).Changes {
		if !c.Duplicate { // the review screen selects these
			acc = append(acc, c)
		}
	}
	out, err := ApplyImport(p, acc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Importing the same CV twice must propose nothing new, also after a promotion.
func TestBughuntR10BImportTwiceAfterPromotion(t *testing.T) {
	p := r10bAccept(t, r10bAccept(t, New()))
	for _, e := range p.Experience {
		if len(e.Bullets) != 1 {
			t.Errorf("%s has bullets %v, want only its own", e.Role, bulletLines(e.Bullets))
		}
	}
}

// The profile has the junior job; the CV adds the promotion.
func TestBughuntR10BPromotionIsANewJob(t *testing.T) {
	p := New()
	p.Experience = []Experience{{Company: "Acme Lojistik", Role: "Accountant", Start: "2020", End: "2022"}}
	Normalize(p)
	p = r10bAccept(t, p)
	if len(p.Experience) != 2 {
		t.Errorf("experience entries = %d, want 2; bullets of %s: %v", len(p.Experience), p.Experience[0].Role, bulletLines(p.Experience[0].Bullets))
	}
}

func TestBughuntR10BBulletNumberInsideAnother(t *testing.T) {
	cv := " led a team of 15 people in the warehouse "
	out, _, _ := verifiedBullets([]cvBullet{{Text: "Led a team of 5 people", Quote: "Led a team of 15 people"}}, cv, cv)
	if len(out) != 0 {
		t.Errorf("accepted %q for a CV that says 15", out[0].Text)
	}
}
