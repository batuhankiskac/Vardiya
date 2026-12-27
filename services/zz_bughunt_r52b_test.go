// file: services/zz_bughunt_r52b_test.go
package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A city typed without Turkish letters is the city the boards' jobs are listed under.
func TestR52TypedCityJoinsTheCityFilter(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(id, title, loc string) model.Job {
		return collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse},
			sources.RawJob{SourceID: id, URL: "https://example.com/" + id, Title: title, LocationText: loc})
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{mk("1", "Hemşire", "Istanbul"), mk("2", "Aşçı", ""), mk("3", "Garson", "")})
	if err != nil {
		t.Fatal(err)
	}
	s := NewJobService(st)
	inCity := func() (int, []model.FacetCount) {
		l, err := s.ListJobs(ctx, model.JobFilter{Cities: []string{"İstanbul"}}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		return l.Total, l.Facets.Cities
	}
	if n, _ := inCity(); n != 1 { // control: the board's "Istanbul" is "İstanbul"
		t.Fatalf("before: %d", n)
	}
	if err := s.SetUserField(ctx, ids[1], "city", "İstanbul"); err != nil {
		t.Fatal(err)
	}
	if n, _ := inCity(); n != 2 { // control: typed with the Turkish letter
		t.Fatalf("İstanbul typed: %d", n)
	}
	if err := s.SetUserField(ctx, ids[2], "city", "istanbul"); err != nil {
		t.Fatal(err)
	}
	if n, f := inCity(); n != 3 || len(f) != 1 {
		t.Errorf("after typing \"istanbul\": %d jobs in İstanbul, city list %v; want 3 and one city", n, f)
	}
}
