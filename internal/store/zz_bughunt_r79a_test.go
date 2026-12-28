package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// From R78B-4: a view with a lowest score counts every job that was not in it at the last look
// as new, also an old one that the user or the source took out for a while.
func TestR79AOldJobIsNotNewInView(t *testing.T) {
	const fetched = "2026-12-01T08:00:00Z"
	for _, min := range []int{60, 0} { // 0: control, a view without a lowest score
		for _, c := range []struct {
			name      string
			f         model.JobFilter
			out, back func(s *Store, id int64) error
		}{
			{"hidden and shown again", model.JobFilter{}, func(s *Store, id int64) error { return s.SetUserState(t.Context(), id, model.StateHidden) },
				func(s *Store, id int64) error { return s.SetUserState(t.Context(), id, model.StateNew) }},
			{"offline for a day", model.JobFilter{HideClosed: true}, func(s *Store, id int64) error {
				_, err := s.db.Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, id)
				return err
			},
				func(s *Store, id int64) error {
					_, err := s.db.Exec(`UPDATE jobs SET closed = 0 WHERE id = ?`, id)
					return err
				}},
			{"home country changed", model.JobFilter{Places: []string{PlaceRemote}}, func(s *Store, id int64) error { s.HomeCountry = func() string { return "US" }; return nil },
				func(s *Store, id int64) error { s.HomeCountry = func() string { return "TR" }; return nil }},
		} {
			t.Run(fmt.Sprintf("%s, lowest score %v", c.name, min), func(t *testing.T) {
				s := openTest(t)
				s.HomeCountry = func() string { return "TR" }
				ctx := t.Context()
				j := job("Acme", "Nurse", "İzmir", model.EmploymentFullTime, model.RemoteRemote, "1")
				j.Country, j.LocationText = "TR", "İzmir, Turkey"
				seedJobs(t, s, fetched, j)
				var id int64
				if err := s.db.QueryRow(`SELECT id FROM jobs`).Scan(&id); err != nil {
					t.Fatal(err)
				}
				if err := s.SaveMatch(ctx, id, MatchRecord{Status: "ranked", Score: 80, At: fetched}); err != nil {
					t.Fatal(err)
				}
				c.f.MinScore = min
				v, err := s.CreateSavedSearch(ctx, "fits", c.f)
				if err != nil || v.Total != 1 {
					t.Fatal(v.Total, err)
				}
				if err := c.out(s, id); err != nil {
					t.Fatal(err)
				}
				if err := s.MarkSavedSearchViewed(ctx, v.ID); err != nil {
					t.Fatal(err)
				}
				if v, _ = s.SavedSearch(ctx, v.ID); v.Total != 0 {
					t.Fatalf("still %d in the view", v.Total)
				}
				if err := c.back(s, id); err != nil {
					t.Fatal(err)
				}
				if v, _ = s.SavedSearch(ctx, v.ID); v.Total != 1 || v.New != 0 {
					t.Errorf("total %d, new %d: the user has seen it before", v.Total, v.New)
				}
			})
		}
	}
}

func TestR79AManyJobsInView(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	var js []model.Job
	for i := range 10000 {
		js = append(js, job("Acme", fmt.Sprintf("Nurse %d", i), "İzmir", model.EmploymentFullTime, model.RemoteOnsite, fmt.Sprint(i)))
	}
	seedJobs(t, s, "2026-12-01T08:00:00Z", js...)
	if _, err := s.db.Exec(`UPDATE jobs SET match_status = 'ranked', match_score = 80`); err != nil {
		t.Fatal(err)
	}
	v, err := s.CreateSavedSearch(ctx, "fits", model.JobFilter{MinScore: 60})
	if err != nil {
		t.Fatal(err)
	}
	from := time.Now()
	_ = s.MarkSavedSearchViewed(ctx, v.ID)
	mark := time.Since(from)
	from = time.Now()
	v, _ = s.SavedSearch(ctx, v.ID)
	var size int
	_ = s.db.QueryRow(`SELECT length(viewed_ids) FROM saved_searches`).Scan(&size)
	t.Logf("mark %v, list %v, %d bytes, total %d new %d", mark, time.Since(from), size, v.Total, v.New)
	if v.New != 0 {
		t.Error("new", v.New)
	}
}
