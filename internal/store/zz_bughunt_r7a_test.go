package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR7ASignedSearch(t *testing.T) {
	s := openTest(t)
	a := job("Acme", "Fullstack Developer", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "1")
	a.DescriptionText = "React ve Node bilen"
	b := job("Disney+", "Data Analyst", "Istanbul", model.EmploymentFullTime, model.RemoteOnsite, "2")
	b.DescriptionText = "SQL, Tableau"
	c := job("Beta", "Embedded Engineer (C++)", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "3")
	c.DescriptionText = "C ve C++ bilen"
	r6cUpsert(t, s, a, b, c)
	for q, want := range map[string]string{"React + Node": "Acme", "Disney+": "Disney+", "C/C++": "Beta", "C++": "Beta"} {
		r, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range r.Items {
			found = found || it.Company == want
		}
		if !found {
			t.Errorf("search %q does not find the %s job (total %d)", q, want, r.Total)
		}
	}
}
