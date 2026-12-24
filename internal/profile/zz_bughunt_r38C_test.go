package profile

import (
	"encoding/json"
	"testing"
)

func r38cPropose(t *testing.T, cur *Profile, cv, answer string) (ImportProposal, *Profile) {
	t.Helper()
	var res cvResult
	if err := json.Unmarshal([]byte(answer), &res); err != nil {
		t.Fatal(err)
	}
	prop := buildProposal(cur, res, cv)
	var take []ImportChange
	for _, c := range prop.Changes {
		if !c.Duplicate {
			take = append(take, c)
		}
	}
	p, err := ApplyImport(cur, take)
	if err != nil {
		t.Fatal(err)
	}
	if is := Validate(p); HasErrors(is) {
		t.Fatalf("%+v", is)
	}
	return prop, p
}

// Cities and certificates of three letters were dropped as unproven.
func TestBughuntR38CShortNames(t *testing.T) {
	prop, p := r38cPropose(t, New(), "Ayşe Örnek\nVan\nCertificates: PMP, 2018\nLicences: SRC\n", `{"basics":{"city":"Van"},
	 "certifications":[{"name":"PMP","date":"2018","quote":"PMP"},{"name":"CPA","quote":"CPA"}],"licences":[{"name":"SRC","quote":"SRC"}]}`)
	if p.Basics.City != "Van" || len(p.Certifications) != 1 || len(p.Licences) != 1 || prop.Dropped != 1 {
		t.Errorf("dropped %d: %+v %+v %+v", prop.Dropped, p.Basics, p.Certifications, p.Licences)
	}
}

// Dates in another form than YYYY-MM were dropped without a word: a job that
// ended became an ongoing one.
func TestBughuntR38CDateForms(t *testing.T) {
	cv := "Globex, Cook, Mart 2019 - 05/2022\nÇırak, 2016 - 2018\nHooli, Aushilfe, März 2015\n"
	for in, want := range map[string]string{
		"2019-03": "2019-03", "2019-3": "2019-03", "03/2019": "2019-03", "3.2019": "2019-03", "Mart 2019": "2019-03", "Mar. 2019": "2019-03", "March 2019": "2019-03",
		"01.03.2019": "2019-03", "2022/05": "2022-05", "2019-03-01": "2019-03-01", "Spring 2019": "2019", "2015-03": "2015-03",
		"2016-01": "2016", "2018-12": "2018", // the CV states no month
		"2021-05": "", "2019 - 2022": "", "Present": "", "": "",
	} {
		b, _ := json.Marshal(in)
		_, p := r38cPropose(t, New(), cv, `{"experience":[{"company":"Globex","type":"unknown","start":`+string(b)+`,"quote":"Globex, Cook"}]}`)
		if got := p.Experience[0].Start; got != want {
			t.Errorf("start %q -> %q, want %q", in, got, want)
		}
	}
	_, p := r38cPropose(t, New(), cv, `{"experience":[{"company":"Globex","role":"Cook","type":"unknown","start":"03/2019","end":"05/2022","quote":"Globex, Cook"}]}`)
	if e := p.Experience[0]; e.Start != "2019-03" || e.End != "2022-05" {
		t.Errorf("%+v", e)
	}
}

// The CV of somebody who left the job since: the profile kept it as ongoing and
// the review said "already in the profile".
func TestBughuntR38CEndedJob(t *testing.T) {
	cur := New()
	cur.Experience = []Experience{{Company: "Globex", Role: "Cook", Start: "2019-03"}}
	cur.Education = []Education{{School: "Ege Üniversitesi", Degree: "Lisans", Start: "2020-09"}}
	Normalize(cur)
	cv := "Globex, Cook, 03/2019 - 05/2022\nEge Üniversitesi, Lisans, 09/2020 - 06/2024\n"
	answer := `{"experience":[{"company":"Globex","role":"Cook","type":"unknown","start":"2019-03","end":"2022-05","quote":"Globex, Cook"}],
	 "education":[{"school":"Ege Üniversitesi","degree":"Lisans","start":"2020-09","end":"2024-06","quote":"Ege Üniversitesi, Lisans"}]}`
	_, p := r38cPropose(t, cur, cv, answer)
	if len(p.Experience) != 1 || p.Experience[0].End != "2022-05" || len(p.Education) != 1 || p.Education[0].End != "2024-06" {
		t.Errorf("%+v %+v", p.Experience, p.Education)
	}
	if cur.Experience[0].End != "" {
		t.Error("the old profile was changed")
	}
	again, _ := r38cPropose(t, p, cv, answer)
	for _, c := range again.Changes {
		if !c.Duplicate {
			t.Errorf("second import: %+v", c)
		}
	}
	// The same school or role in another year, and an end before the start, close nothing.
	cur.Experience[0].Start = "2023-01"
	if _, p = r38cPropose(t, cur, cv, answer); p.Experience[0].End != "" && p.Experience[1].End != "" {
		t.Errorf("%+v", p.Experience)
	}
}
