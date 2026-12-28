package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "+N new since you last looked": a job that enters a view after the user looked is
// new there, also when it was collected before and only its score came later.
func TestR78BNewInViewAfterScoring(t *testing.T) {
	const fetched = "2026-12-01T08:00:00Z"
	for _, c := range []struct {
		name                  string
		storeBefore           bool // the job is collected before the user looks
		scoreBefore, scoreNow float64
		want                  int
	}{
		{"control: seen in the view already", true, 80, 80, 0},
		{"control: scored after, stays below the limit", true, 10, 20, 0},
		{"control: collected and scored after the look", false, 0, 80, 1},
		{"collected before the look, scored 80 after it", true, 10, 80, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := openTest(t)
			ctx := t.Context()
			var id int64
			add := func() {
				seedJobs(t, s, fetched, job("Acme", "Nurse", "İzmir", model.EmploymentFullTime, model.RemoteOnsite, "1"))
				if err := s.db.QueryRowContext(ctx, `SELECT MAX(id) FROM jobs`).Scan(&id); err != nil {
					t.Fatal(err)
				}
			}
			score := func(v float64) {
				if err := s.SaveMatch(ctx, id, MatchRecord{Status: "ranked", Score: v, At: fetched}); err != nil {
					t.Fatal(err)
				}
			}
			if c.storeBefore {
				add()
				score(c.scoreBefore)
			}
			v, err := s.CreateSavedSearch(ctx, "fits", model.JobFilter{MinScore: 60})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.MarkSavedSearchViewed(ctx, v.ID); err != nil {
				t.Fatal(err)
			}
			if !c.storeBefore {
				add()
			}
			score(c.scoreNow)
			got, err := s.SavedSearch(ctx, v.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.New != c.want {
				t.Errorf("total %d, new %d, want %d new", got.Total, got.New, c.want)
			}
		})
	}
}
