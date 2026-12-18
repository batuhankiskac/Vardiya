// Package qualityscan runs the quality rules (internal/quality) over the
// whole job pool and stores the result in job_flags. It lives apart from
// internal/quality because the store imports that package for its types.
package qualityscan

import (
	"context"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Result counts jobs per flag code and jobs auto-closed as old stale rows.
type Result struct {
	Jobs   int            `json:"jobs"`
	Counts map[string]int `json:"counts"`
	Closed int            `json:"closed"`
}

var mu sync.Mutex // one scan at a time; a second caller waits for the first

// Run recomputes every flag and replaces the stored set. It is cheap
// (pure Go over ~10^4 rows) and safe to call after any import or fetch.
func Run(ctx context.Context, st *store.Store, now time.Time) (Result, error) {
	mu.Lock()
	defer mu.Unlock()
	res := Result{Counts: map[string]int{}}
	jobs, err := st.QualityJobs(ctx)
	if err != nil {
		return res, err
	}
	res.Jobs = len(jobs)
	groups := quality.FindDuplicates(jobs)
	members := map[int64]int{}
	for _, g := range groups {
		members[g]++
	}
	out := make(map[int64][]model.JobFlag)
	for _, j := range jobs {
		fs := quality.Assess(j, now)
		if g, ok := groups[j.ID]; ok {
			fs = append(fs, model.JobFlag{Code: quality.CodeDuplicate, Detail: quality.DuplicateDetail(members[g] - 1), Ref: g})
		}
		if len(fs) == 0 {
			continue
		}
		for _, f := range fs {
			res.Counts[f.Code]++
		}
		out[j.ID] = fs
	}
	if err := st.ReplaceFlags(ctx, out); err != nil {
		return res, err
	}
	closed, err := st.CloseOldStaleJobs(ctx, now)
	res.Closed = closed
	return res, err
}
