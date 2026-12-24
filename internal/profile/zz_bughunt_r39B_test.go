package profile

import (
	"encoding/json"
	"testing"
)

// From round 38: an entry that goes on was offered an end date because the CV
// has a finished one at the same place (a promotion, a season, an exchange year).
func TestBughuntR39BStillThere(t *testing.T) {
	jobs := func(role, start string) *Profile {
		p := New()
		p.Experience = []Experience{{Company: "Globex", Role: role, Start: start}}
		return p
	}
	study := New()
	study.Education = []Education{{School: "Ege Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2020-09"}}
	for name, c := range map[string]struct {
		cur        *Profile
		cv, answer string
		end        string
	}{
		"promotion": {jobs("Senior Accountant", "2019"), "Globex Accountant 01/2019 - 11/2019, Globex Senior Accountant 12/2019 - today",
			`{"experience":[{"company":"Globex","role":"Accountant","type":"unknown","start":"2019-01","end":"2019-11","quote":"Globex Accountant"},{"company":"Globex","role":"Senior Accountant","type":"unknown","start":"2019-12","quote":"Globex Senior Accountant"}]}`, ""},
		"exchange year": {study, "Ege Üniversitesi İşletme Lisans 09/2020 - devam, Ege Üniversitesi Erasmus 09/2020 - 06/2021",
			`{"education":[{"school":"Ege Üniversitesi","field":"İşletme","degree":"Lisans","start":"2020-09","quote":"Ege Üniversitesi"},{"school":"Ege Üniversitesi","field":"Erasmus","start":"2020-09","end":"2021-06","quote":"Ege Üniversitesi"}]}`, ""},
		"exchange year alone": {study, "Ege Üniversitesi Erasmus 09/2020 - 06/2021",
			`{"education":[{"school":"Ege Üniversitesi","field":"Erasmus","start":"2020-09","end":"2021-06","quote":"Ege Üniversitesi"}]}`, ""},
		"graduated": {study, "Ege Üniversitesi İşletme 09/2020 - 06/2024",
			`{"education":[{"school":"Ege Üniversitesi","field":"İşletme","start":"2020-09","end":"2024-06","quote":"Ege Üniversitesi"}]}`, "2024-06"},
		"left": {jobs("Accountant", "2019"), "Globex Accountant 01/2019 - 11/2021, Hooli Accountant 12/2021 - today",
			`{"experience":[{"company":"Globex","role":"Accountant","type":"unknown","start":"2019-01","end":"2021-11","quote":"Globex Accountant"},{"company":"Hooli","role":"Accountant","type":"unknown","start":"2021-12","quote":"Hooli Accountant"}]}`, "2021-11"},
	} {
		Normalize(c.cur)
		var id string
		if len(c.cur.Experience) > 0 {
			id = c.cur.Experience[0].ID
		} else {
			id = c.cur.Education[0].ID
		}
		_, p := r38cPropose(t, c.cur, c.cv, c.answer)
		got := "missing"
		for _, e := range p.Experience {
			if e.ID == id {
				got = e.End
			}
		}
		for _, e := range p.Education {
			if e.ID == id {
				got = e.End
			}
		}
		if got != c.end {
			t.Errorf("%s: end %q, want %q", name, got, c.end)
		}
	}
}

// From round 38: a month set apart from its year by a space or another sign was
// "not in the CV", and "2019 - Present" as an end became 2019.
func TestBughuntR39BDates(t *testing.T) {
	for _, c := range [][4]string{ // CV, answer, start, end
		{"09 2018 - 06 2022", "2018-09|2022-06", "2018-09", "2022-06"},
		{"09–2018 / 06–2022", "2018-09|2022-06", "2018-09", "2022-06"},
		{"(09|2018) (06|2022)", "2018-09|2022-06", "2018-09", "2022-06"},
		{"2018 - 2022", "2018-01|2022-12", "2018", "2022"},
		{"2018/19 - 2021/22", "2018-09|2022-06", "2018", "2022"},
		{"2019 - Present", "2019|2019 - Present", "2019", ""},
		{"2022 - 2026 (expected)", "2022|2026 (expected)", "2022", "2026"},
	} {
		var start, end string
		for i, r := range c[1] {
			if r == '|' {
				start, end = c[1][:i], c[1][i+1:]
			}
		}
		b, _ := json.Marshal(map[string]any{"experience": []any{map[string]any{"company": "Globex", "role": "Cook", "type": "unknown", "start": start, "end": end, "quote": "Globex Cook"}}})
		_, p := r38cPropose(t, New(), "Globex Cook: "+c[0]+"\n", string(b))
		if e := p.Experience[0]; e.Start != c[2] || e.End != c[3] {
			t.Errorf("%s: %q..%q, want %q..%q", c[0], e.Start, e.End, c[2], c[3])
		}
	}
}
