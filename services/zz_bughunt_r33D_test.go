package services

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The confirmed translation of a label stayed after the label was changed, so
// the English CV went on showing the old job title.
func TestBughuntR33DChangedLabelLosesTranslation(t *testing.T) {
	ctx := context.Background()
	s := NewProfileService(profile.File{Path: filepath.Join(t.TempDir(), "profile.yaml")}, r14Store(t), nil)
	p := profile.Profile{Basics: profile.Basics{Name: "Deniz Kaya"}, Experience: []profile.Experience{
		{ID: "exp.a", Company: "Atölye", CompanyEN: "Workshop", Role: "Yaz Stajyeri", RoleEN: "Summer Intern", Start: "2025-07"}}}
	if r := s.Save(ctx, p); r.Error != "" {
		t.Fatal(r.Error)
	}
	p.Experience[0].Role = "Kıdemli Mühendis"
	r := s.Save(ctx, p)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	if e := r.Doc.Profile.Experience[0]; e.RoleEN != "" || e.CompanyEN != "Workshop" {
		t.Errorf("role_en %q, company_en %q; want the old title gone, the company kept", e.RoleEN, e.CompanyEN)
	}
}
