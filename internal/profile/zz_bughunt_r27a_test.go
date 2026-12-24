package profile

import (
	"encoding/json"
	"testing"
)

// Names of letters joined by a sign or a space have no word of three letters.
func TestBughuntR27AShortNames(t *testing.T) {
	cv := "Ayşe Yılmaz\nH&M, Satış Danışmanı, 2019 - 2020\nD&R | İK IT | 2020 - 2021\nAT & T, UX/UI, 2021 - 2022\nSertifika: C1 CE, 2020\n"
	var res cvResult
	if err := json.Unmarshal([]byte(`{"experience":[
	{"company":"H&M","role":"Satış Danışmanı","type":"full_time","start":"2019","end":"2020","quote":"H&M, Satış Danışmanı","bullets":[]},
	{"company":"D&R","role":"İK IT","type":"full_time","start":"2020","end":"2021","quote":"D&R | İK IT","bullets":[]},
	{"company":"AT&T","role":"UX/UI","type":"full_time","start":"2021","end":"2022","quote":"AT & T, UX/UI","bullets":[]},
	{"company":"P&G","role":"Satış Danışmanı","type":"full_time","start":"2019","end":"2020","quote":"H&M, Satış Danışmanı","bullets":[]}],
	"certifications":[{"name":"C1 CE","quote":"Sertifika: C1 CE"}]}`), &res); err != nil {
		t.Fatal(err)
	}
	pr := buildProposal(New(), res, cv)
	p, err := ApplyImport(New(), pr.Changes)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Dropped != 1 || len(p.Experience) != 3 || len(p.Certifications) != 1 {
		t.Fatalf("dropped %d, %+v", pr.Dropped, p.Experience)
	}
	for _, e := range p.Experience {
		if e.Role == "" || e.Company == "P&G" {
			t.Errorf("%+v", e)
		}
	}
}
