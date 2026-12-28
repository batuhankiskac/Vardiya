package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/remind"
)

// Round 63, reviewer B: merging and undoing it.

// The saved copy has the deadline of its posting, the kept one names none. After
// the merge the kept job stands for both: its deadline must still be told.
func TestR63BMergeKeepsTheDeadlineOfThePosting(t *testing.T) {
	soon := time.Now().UTC().Add(60 * time.Hour).Truncate(time.Second)
	for _, c := range []struct {
		name   string
		merge  bool
		inDup  string // deadline named by the copy's posting
		inKept string
		typed  bool // the user typed it into the copy
	}{
		{"deadline only on the copy's posting", true, model.FormatTime(soon), "", false},
		{"control: not merged", false, model.FormatTime(soon), "", false},
		{"control: the user typed it", true, model.FormatTime(soon), "", true},
		{"control: the kept posting names it", true, "", model.FormatTime(soon), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(a, b *model.Job) {
				a.DeadlineAt = c.inKept
				if !c.typed {
					b.DeadlineAt = c.inDup
				}
			})
			if c.typed {
				r59bMust(t, s.SetUserField(ctx, dup, "deadline", c.inDup))
			}
			r59bMust(t, s.SetUserState(ctx, dup, model.StateSaved))
			if c.merge {
				r59bMust(t, s.MergeJobs(ctx, dup, kept, model.FormatTime(time.Now())))
			}
			jobs, err := s.ListTracked(ctx)
			r59bMust(t, err)
			if len(jobs) != 1 || jobs[0].State != model.StateSaved {
				t.Fatalf("control: one saved job expected: %+v", jobs)
			}
			if got := remind.CandidatesIn(jobs, time.Now(), "en"); len(got) != 1 {
				t.Errorf("deadline in 60 hours: %d reminders, want 1 (stored deadline %q)", len(got), jobs[0].Deadline)
			}
		})
	}
}

// Undoing a merge takes the star it gave back, unless the user has worked on the
// kept job since: notes, a next step or a contact are such work.
func TestR63BUndoKeepsAJobTheUserWorkedOn(t *testing.T) {
	for _, c := range []struct {
		name string
		work func(t *testing.T, s *Store, kept int64)
		want model.UserState
	}{
		{"notes written since", func(t *testing.T, s *Store, kept int64) {
			r59bMust(t, s.SaveTracking(ctx, kept, model.TrackingUpdate{Notes: "Phoned them, wants a CV by Friday", Contact: "Ayşe"}))
		}, model.StateSaved},
		{"control: nothing done", func(*testing.T, *Store, int64) {}, model.StateNew},
		{"control: applied since", func(t *testing.T, s *Store, kept int64) {
			r59bMust(t, s.SetUserState(ctx, kept, model.StateApplied))
		}, model.StateApplied},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, nil)
			r59bMust(t, s.SetUserState(ctx, dup, model.StateSaved))
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			c.work(t, s, kept)
			r59bMust(t, s.UnmergeJob(ctx, dup))
			j, err := s.GetJob(ctx, kept)
			r59bMust(t, err)
			if j.UserState != c.want {
				t.Errorf("kept job is %q, want %q", j.UserState, c.want)
			}
			jobs, err := s.ListTracked(ctx)
			r59bMust(t, err)
			on := false
			for _, x := range jobs {
				on = on || x.ID == kept
			}
			if on != (c.want != model.StateNew) {
				t.Errorf("on the tracker = %v", on)
			}
		})
	}
}
