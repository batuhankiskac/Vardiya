package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The inbox filter looks up only the first city in the wanted part, too.
func TestR62APartFilterWithSeveralCities(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range [][2]string{{"Glasgow", "Glasgow / London, UK"}, {"London", "London / Glasgow, UK"}, {"London", "London, UK"}} {
		j := model.Job{CanonicalKey: p[1], Source: model.ATSLever, SourceID: p[1], Title: p[1], Company: "Acme", CompanySlug: "acme", City: p[0], Country: "GB", LocationText: p[1],
			Remote: model.RemoteOnsite, EmploymentType: model.EmploymentUnknown}
		if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	for _, place := range []string{"Glasgow", "Scotland"} { // the first is the control
		l, err := s.ListJobs(ctx, model.JobFilter{Places: []string{place}}, model.Page{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		if l.Total != 2 {
			t.Errorf("%s: %d jobs, want the 2 with an office in Glasgow", place, l.Total)
		}
	}
}
