package profile

import "testing"

// Round 33 dropped the translation of a changed label, but not that of a
// cleared one: the English CV went on showing the deleted degree or role.
func TestBughuntR34AClearedLabelLosesTranslation(t *testing.T) {
	mk := func(role, degree string) *Profile {
		return &Profile{
			Experience: []Experience{{ID: "exp.a", Company: "Atölye", CompanyEN: "Workshop", Role: role, RoleEN: "Summer Intern"}},
			Education:  []Education{{ID: "edu.a", School: "Ege Üniversitesi", Degree: degree, DegreeEN: "Associate"}},
		}
	}
	next := mk("", " ")
	DropStaleLabels(mk("Yaz Stajyeri", "Önlisans"), next)
	e, d := next.Experience[0], next.Education[0]
	if got := Pick("en", e.Role, e.RoleEN, e.RoleTR); got != "" {
		t.Errorf("cleared role shown as %q", got)
	}
	if d.DegreeEN != "" || e.CompanyEN != "Workshop" {
		t.Errorf("degree_en %q, company_en %q", d.DegreeEN, e.CompanyEN)
	}
	// Written by hand with a translation only: nothing was cleared.
	next = mk("", "")
	DropStaleLabels(mk("", ""), next)
	if next.Experience[0].RoleEN != "Summer Intern" {
		t.Error("a translation without a base text was dropped")
	}
}
