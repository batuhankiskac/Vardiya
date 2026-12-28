package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 67, reviewer A. a gives k1 its deadline and goes offline; k1 is still online.
// Merged into k2, k1 had the deadline a moment ago and k2 gets none.
func TestR67ACopiedDeadlineOfAnOfflineCopy(t *testing.T) {
	for _, c := range []struct {
		name           string
		chain, offline bool
	}{
		{"control: chain, all online", true, false},
		{"control: direct, the copy goes offline", false, true},
		{"chain, the first copy went offline", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, k1, a := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = r64aDay(10) })
			k2 := r64aAdd(t, s, 2, "")
			off := func() {
				if c.offline {
					_, err := s.DB().Exec(`UPDATE job_sources SET active = 0 WHERE job_id = ?`, a)
					r59bMust(t, err)
				}
			}
			last := k2
			if c.chain {
				r59bMust(t, s.MergeJobs(ctx, a, k1, r59bDay2))
				off()
				if got := r64aDeadline(t, s, k1); got != r64aDay(10) {
					t.Fatalf("setup: %q", got)
				}
				r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
			} else {
				r59bMust(t, s.MergeJobs(ctx, a, k2, r59bDay2))
				off()
				r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
			}
			if got := r64aDeadline(t, s, last); got != r64aDay(10) {
				t.Errorf("deadline %q, want %q", got, r64aDay(10))
			}
		})
	}
}
