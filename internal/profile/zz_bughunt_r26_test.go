package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBughuntR26Unverified(t *testing.T) {
	cv := "Ayse Yilmaz\nEge University, Economics, 2018 - 2022\nAccountant at Kuzey Ltd, 2022 - 2024\nKept the books\n"
	var res cvResult
	if err := json.Unmarshal([]byte(`{"education":[{"school":"Ege University","field":"Economics","start":"2018","end":"2022","notes":"Graduated first in class with high honours","quote":"Ege University, Economics"}],
	"experience":[{"company":"Deloitte","role":"Senior Auditor","type":"full_time","location":"London","start":"2015-03","end":"2024","quote":"Kept the books","bullets":[]}],
	"certifications":[{"name":"CPA","issuer":"AICPA","date":"2020","quote":"Kept the books"}]}`), &res); err != nil {
		t.Fatal(err)
	}
	pr := buildProposal(New(), res, cv)
	p, err := ApplyImport(New(), pr.Changes)
	if err != nil {
		t.Fatal(err)
	}
	shown := ""
	for _, c := range pr.Changes {
		shown += c.Title + " | " + strings.Join(c.Lines, " | ") + "\n"
	}
	if len(p.Education) > 0 && p.Education[0].Notes != "" {
		t.Errorf("invented note saved: %q; shown in the review: %v", p.Education[0].Notes, strings.Contains(shown, "honours"))
	}
	if len(p.Experience) > 0 {
		t.Errorf("invented job saved: %+v", p.Experience[0])
	}
	if len(p.Certifications) > 0 {
		t.Errorf("invented certificate saved: %+v", p.Certifications[0])
	}
	t.Log(shown)
	var r2 cvResult
	_ = json.Unmarshal([]byte(`{"basics":{"phone":"not stated"}}`), &r2)
	for _, c := range buildProposal(New(), r2, cv).Changes {
		t.Errorf("phone: %v", c.Lines)
	}
}

// PR-5, the other side: what the CV says in other forms stays.
func TestBughuntR26VerifiedEntriesStay(t *testing.T) {
	cv := "AYŞE YILMAZ\n+90 (532) 111 22 33\nEge Üniversitesi'nde İktisat (İngilizce), 09/18 - 06/22, Onur öğrencisi\n" +
		"Kuzey Lojistik A.Ş.'de Muhasebecilik, İzmir, 07.2022 - devam\nKept the books\n3M | Technician | 2017\nTÜRMOB: SMMM belgesi 2023\n"
	var res cvResult
	if err := json.Unmarshal([]byte(`{"basics":{"phone":"+90 532 111 22 33"},"education":[{"school":"Ege Üniversitesi","degree":"Lisans","field":"İktisat","start":"2018-09","end":"2022-06","notes":"Onur öğrencisi","quote":"Ege Üniversitesi'nde İktisat"}],
	"experience":[{"company":"Kuzey Lojistik A.Ş.","role":"Muhasebeci","type":"full_time","location":"İzmir, Türkiye","start":"2022-07","quote":"Kept the books","bullets":[]},
	{"company":"3M","role":"Technician","type":"full_time","start":"2017","quote":"3M | Technician","bullets":[]}],
	"certifications":[{"name":"SMMM","issuer":"TÜRMOB","date":"2023","quote":"SMMM belgesi"}]}`), &res); err != nil {
		t.Fatal(err)
	}
	pr := buildProposal(New(), res, cv)
	p, err := ApplyImport(New(), pr.Changes)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Dropped != 0 || len(p.Education) != 1 || len(p.Experience) != 2 || len(p.Certifications) != 1 || p.Basics.Phone == "" {
		t.Fatalf("dropped %d: %+v", pr.Dropped, p)
	}
	ed, ex, ce := p.Education[0], p.Experience, p.Certifications[0]
	if ed.Field == "" || ed.Notes == "" || ed.Start != "2018-09" || ed.End != "2022-06" {
		t.Errorf("%+v", ed)
	}
	if ex[0].Role == "" || ex[0].Location == "" || ex[0].Start != "2022-07" || ex[1].Role == "" || ex[1].Start != "2017" {
		t.Errorf("%+v", ex)
	}
	if ce.Issuer == "" || ce.Date != "2023" {
		t.Errorf("%+v", ce)
	}
}
