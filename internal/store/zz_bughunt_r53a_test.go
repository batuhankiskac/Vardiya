// file: internal/store/zz_bughunt_r53a_test.go
package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A corrected city changes the city only: the job is still in its country.
func TestR53CorrectedCityKeepsTheCountrySearchable(t *testing.T) {
	s := openTest(t)
	j := job("acme", "Nurse", "Berlin, Germany", model.EmploymentFullTime, model.RemoteOnsite, "1")
	j.City, j.Country = "Berlin", "DE"
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	find := func(q string) model.JobList {
		l, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := find("nurse germany")
	if l.Total != 1 { // control
		t.Fatalf("before: %d", l.Total)
	}
	if err := s.SetUserField(ctx, l.Items[0].ID, "city", "Potsdam"); err != nil {
		t.Fatal(err)
	}
	if l := find("nurse potsdam"); l.Total != 1 || l.Items[0].Country != "DE" { // control
		t.Fatalf("potsdam: %+v", l)
	}
	if l := find("nurse germany"); l.Total != 1 {
		t.Errorf(`"nurse germany" finds %d jobs after Berlin was corrected to Potsdam (country still DE), want 1`, l.Total)
	}
}
