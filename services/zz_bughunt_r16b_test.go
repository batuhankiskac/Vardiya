package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestBughuntR16BAddedCompanyNoteInEnglish(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	co, err := userCompany("Acme", "greenhouse", "acme", "")
	if err != nil || co.Note == "Elle eklendi" {
		t.Fatalf("note %q, %v", co.Note, err)
	}
}

// Same board name on the EU region of an ATS, not added before.
func TestBughuntR16BOtherBoardSameSlug(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewSourceService(st, nil, nil)
	if _, err := s.AddCompany(t.Context(), "A", "lever", "acme", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCompany(t.Context(), "B", "lever", "acme", "eu"); err != nil {
		t.Errorf("eu: %v", err)
	}
	if _, err := s.AddCompany(t.Context(), "C", "ashby", "acme", ""); err != nil {
		t.Errorf("ashby: %v", err)
	}
}

func TestBughuntR16BCompanyCardWithoutCompany(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(t.Context(), "2026-12-20T10:00:00Z", []model.Job{
		{Source: "linkedin", SourceID: "1", CanonicalKey: "k1", CompanySlug: "email-linkedin-1", Title: "X", URL: "https://example.com/1"},
		{Source: "greenhouse", SourceID: "2", CanonicalKey: "k2", CompanySlug: "acme", Company: "Acme", Title: "Y", URL: "https://example.com/2"}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewInsightsService(&insights.Engine{Store: st}, nil, st).CompanyCardForJob(t.Context(), ids[0])
	if err != nil || len(c.Jobs) != 1 {
		t.Fatalf("%d jobs, %v", len(c.Jobs), err)
	}
}
