package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR9CPlaceIsAWord(t *testing.T) {
	s := openTest(t)
	mk := func(co, city, loc, id string) model.Job {
		j := job(co, "Dev", city, model.EmploymentFullTime, model.RemoteOnsite, id)
		j.LocationText = loc
		return j
	}
	r6cUpsert(t, s, mk("A", "Van", "Van, Türkiye", "1"), mk("B", "Vancouver", "Vancouver, Canada", "2"),
		mk("C", "Kars", "Kars", "3"), mk("D", "İzmir", "Karşıyaka, İzmir", "4"))
	for _, p := range []string{"Van", "Kars"} {
		r, err := s.ListJobs(ctx, model.JobFilter{Places: []string{p}}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range r.Items {
			if it.City != p {
				t.Errorf("place %q lists a job in %q", p, it.LocationText)
			}
		}
	}
}
