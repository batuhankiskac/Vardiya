package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 77, reviewer B. A saved copy was merged into a new job, which took over its star.
// What the user does with the kept job after that keeps it on the tracker when the merge
// is undone; interview questions do not count.
func TestR77BUndoOfAMergeKeepsAJobTheUserWorkedOn(t *testing.T) {
	for _, c := range []struct {
		name string
		work func(t *testing.T, s *Store, kept int64)
		want model.UserState
	}{
		{"interview questions made", func(t *testing.T, s *Store, kept int64) {
			_, err := s.DB().Exec(`INSERT INTO interview_prep(job_id, data, profile_version, created_at, updated_at) VALUES (?, '{"questions":[{"id":"q1","answer":"mine"}]}', '', ?, ?)`, kept, r59bDay2, r59bDay2)
			r59bMust(t, err)
		}, model.StateSaved},
		{"control: a note", func(t *testing.T, s *Store, kept int64) {
			r59bMust(t, s.SaveTracking(ctx, kept, model.TrackingUpdate{Notes: "Called them"}))
		}, model.StateSaved},
		{"control: a next step", func(t *testing.T, s *Store, kept int64) {
			r59bMust(t, s.SaveTracking(ctx, kept, model.TrackingUpdate{NextAction: "Interview"}))
		}, model.StateSaved},
		{"control: nothing done", func(*testing.T, *Store, int64) {}, model.StateNew},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(_, _ *model.Job) {})
			r59bMust(t, s.SetUserState(ctx, dup, model.StateSaved))
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			if j, _ := s.GetJob(ctx, kept); j.UserState != model.StateSaved {
				t.Fatalf("the star did not move: %q", j.UserState)
			}
			c.work(t, s, kept)
			r59bMust(t, s.UnmergeJob(ctx, dup))
			if j, _ := s.GetJob(ctx, kept); j.UserState != c.want {
				t.Errorf("after the undo the kept job is %q, want %q", j.UserState, c.want)
			}
		})
	}
}
