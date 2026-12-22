package store

import (
	"context"
	"testing"
)

// ST-30 moved the preparation on a merge, but undoing the merge leaves it on the
// other job.
func TestBughuntR17AUnmergeReturnsInterviewPrep(t *testing.T) {
	ctx := context.Background()
	st, ids := r16Store(t)
	if err := st.PutPrep(ctx, PrepRow{JobID: ids[1], Data: `{"questions":[]}`}); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-20T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.UnmergeJob(ctx, ids[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetPrep(ctx, ids[1]); err != nil {
		t.Errorf("own preparation gone after undo: %v", err)
	}
	if _, err := st.GetPrep(ctx, ids[0]); err == nil {
		t.Error("the other job shows a preparation written for this one")
	}
}
