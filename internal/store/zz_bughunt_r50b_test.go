// file: internal/store/zz_bughunt_r50b_test.go
package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r50Pair(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	job := func(src model.ATS, slug, sid string) model.Job {
		return model.Job{CanonicalKey: slug + "|nurse|istanbul", Source: src, SourceID: sid, URL: "https://x.example/" + slug, Title: "Nurse",
			Company: "Acme", CompanySlug: slug, City: "İstanbul", DescriptionText: "Night shifts"}
	}
	ids, _, err := st.UpsertJobs(context.Background(), "2027-01-01T10:00:00Z",
		[]model.Job{job(model.ATSLever, "acme", "1"), job(model.ATSYouthall, "acme-saglik", "2")})
	if err != nil {
		t.Fatal(err)
	}
	return st, ids[0], ids[1]
}

func r50Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func r50Tracked(t *testing.T, st *Store) []model.TrackedJob {
	t.Helper()
	l, err := st.ListTracked(context.Background())
	r50Must(t, err)
	return l
}

// A saved job merged into another one stays on the tracker through the kept job.
func TestR50SavedCopyMergedStaysOnTracker(t *testing.T) {
	ctx := context.Background()
	for _, kept := range []model.UserState{model.StateNew, model.StateSaved, model.StateApplied, model.StateRejected, model.StateHidden} {
		t.Run(string(kept), func(t *testing.T) {
			st, keep, dup := r50Pair(t)
			r50Must(t, st.SetUserState(ctx, keep, kept))
			r50Must(t, st.SetUserState(ctx, dup, model.StateSaved))
			if err := st.MergeJobs(ctx, dup, keep, "2027-01-02T10:00:00Z"); err != nil {
				return // refusing is fine too: the saved job stays visible
			}
			if l := r50Tracked(t, st); len(l) != 1 {
				t.Errorf("kept job %s: %d cards on the tracker, want 1: the saved job is gone", kept, len(l))
			}
		})
	}
}

// A deadline the user entered survives a merge (or the merge is refused).
func TestR50MergeKeepsTheUsersDeadline(t *testing.T) {
	ctx := context.Background()
	const dl = "2027-02-10T20:59:59Z"
	for _, c := range []struct {
		name string
		set  func(*Store, int64) error
	}{
		{"tracking box", func(s *Store, id int64) error { return s.SaveTracking(ctx, id, model.TrackingUpdate{DeadlineAt: dl}) }},
		{"field editor", func(s *Store, id int64) error { return s.SetUserField(ctx, id, "deadline", dl) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, keep, dup := r50Pair(t)
			r50Must(t, st.SetUserState(ctx, dup, model.StateSaved))
			r50Must(t, c.set(st, dup))
			if l := r50Tracked(t, st); len(l) != 1 || l[0].Deadline != dl {
				t.Fatalf("before the merge: %+v", l)
			}
			_ = st.MergeJobs(ctx, dup, keep, "2027-01-02T10:00:00Z")
			if l := r50Tracked(t, st); len(l) != 1 || l[0].Deadline != dl {
				t.Errorf("after the merge: %+v, want the deadline %s", l, dl)
			}
		})
	}
}

// Undoing a merge gives back what was there before it.
func TestR50UnmergeGivesTheStatesBack(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name      string
		keep, dup model.UserState
		between   model.UserState // set by the user on the kept job after the merge
		want      int
	}{
		{"copy was saved", model.StateNew, model.StateSaved, "", 1},
		{"kept was saved", model.StateSaved, model.StateNew, "", 1},
		{"both were saved", model.StateSaved, model.StateSaved, "", 2},
		{"kept was applied to since", model.StateNew, model.StateSaved, model.StateApplied, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, keep, dup := r50Pair(t)
			r50Must(t, st.SetUserState(ctx, keep, c.keep))
			r50Must(t, st.SetUserState(ctx, dup, c.dup))
			r50Must(t, st.MergeJobs(ctx, dup, keep, "2027-01-02T10:00:00Z"))
			if c.between != "" {
				r50Must(t, st.SetUserState(ctx, keep, c.between))
			}
			r50Must(t, st.UnmergeJob(ctx, dup))
			if l := r50Tracked(t, st); len(l) != c.want {
				t.Errorf("%d cards on the tracker, want %d: %+v", len(l), c.want, l)
			}
		})
	}
}
