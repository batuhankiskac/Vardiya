package store

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 66, reviewer A: random merges and undos. A job without a merge has the deadline
// of its own posting, one with merges its own or that of an online copy merged into it.
func TestR66ARandomMerges(t *testing.T) {
	for seed := int64(0); seed < 150; seed++ {
		r := rand.New(rand.NewSource(seed))
		own := map[int64]string{}
		var ids []int64
		pick := func(n int) string {
			if r.Intn(2) == 0 {
				return ""
			}
			return r64aDay(5 + n)
		}
		o1, o2 := pick(1), pick(2)
		s, a, b := r59bPair(t, func(k, d *model.Job) { k.DeadlineAt, d.DeadlineAt = o1, o2 })
		ids, own[a], own[b] = []int64{a, b}, o1, o2
		for i := 3; i <= 5; i++ {
			o := pick(i)
			id := r64aAdd(t, s, i, o)
			ids, own[id] = append(ids, id), o
		}
		log := ""
		for step := 0; step < 25; step++ {
			x, y := ids[r.Intn(5)], ids[r.Intn(5)]
			var is int
			r59bMust(t, s.DB().QueryRow(`SELECT COUNT(*) FROM job_merges WHERE ?1 IN (job_id, into_id)`, x).Scan(&is))
			if is == 0 { // no chains, see TestR66AUndoInsideAChain
				err := s.MergeJobs(ctx, x, y, r59bDay2)
				log += fmt.Sprintf(" m%d>%d(%v)", x, y, err == nil)
			} else if r.Intn(3) == 0 {
				r59bMust(t, s.UnmergeJob(ctx, x))
				log += fmt.Sprintf(" u%d", x)
			}
			for _, id := range ids {
				var merged int
				r59bMust(t, s.DB().QueryRow(`SELECT COUNT(*) FROM job_merges WHERE job_id = ?`, id).Scan(&merged))
				if merged > 0 {
					continue
				}
				ok := map[string]bool{own[id]: true}
				if own[id] == "" {
					rows, err := s.DB().Query(`SELECT job_id FROM job_merges WHERE into_id = ?`, id)
					r59bMust(t, err)
					for rows.Next() {
						var c int64
						r59bMust(t, rows.Scan(&c))
						if own[c] != "" {
							delete(ok, "")
							ok[own[c]] = true
						}
					}
					rows.Close()
				}
				if got := r64aDeadline(t, s, id); !ok[got] {
					t.Fatalf("seed %d:%s: job %d has %q, want one of %v (own %v)", seed, log, id, got, ok, own)
				}
			}
		}
	}
}

// a -> k1 -> k2, then a alone is taken back: nothing merged into k2 names a deadline now.
func TestR66AUndoInsideAChain(t *testing.T) {
	for _, chain := range []bool{false, true} {
		s, k1, a := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = r64aDay(10) })
		k2 := r64aAdd(t, s, 2, "")
		if chain {
			r59bMust(t, s.MergeJobs(ctx, a, k1, r59bDay2))
			r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
		} else { // control: the same three jobs, both merged directly
			r59bMust(t, s.MergeJobs(ctx, a, k2, r59bDay2))
			r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
		}
		if got := r64aDeadline(t, s, k2); got != r64aDay(10) {
			t.Fatalf("setup: %q", got)
		}
		r59bMust(t, s.UnmergeJob(ctx, a))
		if got := r64aDeadline(t, s, k2); got != "" {
			t.Errorf("chain=%v: %q, the copy that gave it is a job of its own again", chain, got)
		}
	}
}
