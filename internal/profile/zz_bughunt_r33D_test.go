package profile

import (
	"strings"
	"testing"
)

// An entry whose name was cleared was dropped with everything in it, and the
// screen said "saved".
func TestBughuntR33DNamelessEntryIsKept(t *testing.T) {
	p := &Profile{
		Education:      []Education{{Start: "2020-09", GPA: 3.2}, {School: " "}},
		Experience:     []Experience{{Role: "", Company: "", Start: "2024-01", Bullets: []Bullet{{Text: "20 hastaya baktı."}}}, {Type: "internship"}},
		Projects:       []Project{{ID: "proj.a", Bullets: []Bullet{{ID: "proj.a.b1", Text: "Sunucu yazdı."}}}, {Name: " ", Bullets: []Bullet{{Text: " "}}}},
		Languages:      []Language{{Level: "C1"}, {Language: " "}},
		Certifications: []Certification{{Issuer: "Kızılay"}, {}},
		Licences:       []Licence{{Class: "B"}, {}},
	}
	Normalize(p)
	Normalize(p)
	if len(p.Education) != 1 || len(p.Experience) != 1 || len(p.Projects) != 1 || len(p.Languages) != 1 || len(p.Certifications) != 1 || len(p.Licences) != 1 {
		t.Fatalf("want one entry of each kind: %+v", p)
	}
	if len(p.Projects[0].Bullets) != 1 {
		t.Errorf("project bullets lost: %+v", p.Projects[0])
	}
	got := map[string]bool{}
	for _, is := range Validate(p) {
		if is.Severity == SevError {
			got[is.Path] = true
		}
	}
	for _, path := range []string{"education[0]", "experience[0]", "projects[0].name", "languages[0].language", "certifications[0].name", "licences[0].name"} {
		found := false
		for g := range got {
			found = found || strings.HasPrefix(g, path)
		}
		if !found {
			t.Errorf("no error for %s, have %v", path, got)
		}
	}
}

func TestBughuntR33DDropStaleLabels(t *testing.T) {
	mk := func(role, en string) *Profile {
		return &Profile{Experience: []Experience{{ID: "exp.a", Company: "Atölye", CompanyEN: "Workshop", Role: role, RoleEN: en}}}
	}
	for _, c := range []struct{ name, was, wasEN, now, nowEN, want string }{
		{"new role", "Yaz Stajyeri", "Summer Intern", "Kıdemli Mühendis", "Summer Intern", ""},
		{"same role", "Yaz Stajyeri", "Summer Intern", "Yaz Stajyeri", "Summer Intern", "Summer Intern"},
		{"spelling only", "yaz stajyeri", "Summer Intern", "Yaz Stajyeri", "Summer Intern", "Summer Intern"},
		{"both changed", "Yaz Stajyeri", "Summer Intern", "Hemşire", "Nurse", "Nurse"},
		{"translation added", "Hemşire", "", "Hemşire", "Nurse", "Nurse"},
	} {
		next := mk(c.now, c.nowEN)
		DropStaleLabels(mk(c.was, c.wasEN), next)
		if e := next.Experience[0]; e.RoleEN != c.want || e.CompanyEN != "Workshop" {
			t.Errorf("%s: role_en %q, want %q; company_en %q", c.name, e.RoleEN, c.want, e.CompanyEN)
		}
	}
	// A new item takes nothing from the others, and the order does not matter.
	next := &Profile{Experience: []Experience{{ID: "exp.b", Role: "Hemşire", RoleEN: "Nurse"}, mk("Yaz Stajyeri", "Summer Intern").Experience[0]}}
	DropStaleLabels(mk("Yaz Stajyeri", "Summer Intern"), next)
	if next.Experience[0].RoleEN != "Nurse" || next.Experience[1].RoleEN != "Summer Intern" {
		t.Errorf("reordered: %+v", next.Experience)
	}
}
