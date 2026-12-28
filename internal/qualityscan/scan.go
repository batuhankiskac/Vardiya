// Package qualityscan runs the quality rules (internal/quality) over the
// whole job pool and stores the result in job_flags. It is the orchestration
// layer between the pure rules and the store: the store serves plain job rows
// and flag-table access, and every rule decision (stale age, duplicate
// grouping, suspicious text, which candidates are old enough to close) is
// made here, outside the store.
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

// ruleJobs maps the store's plain rows onto the rule input type. The mapping
// is pure plumbing; every rule decision stays in internal/quality.
func ruleJobs(rows []store.QualityJobRow) []quality.Job {
	jobs := make([]quality.Job, len(rows))
	for i, r := range rows {
		jobs[i] = quality.Job{
			ID: r.ID, Source: r.Source, Title: r.Title, Company: r.Company, CompanySlug: r.CompanySlug,
			City: r.City, URL: r.URL, ApplyURL: r.ApplyURL, Description: r.Description,
			PostedAt: r.PostedAt, DeadlineAt: r.DeadlineAt, LastSeenAt: r.LastSeenAt, Closed: r.Closed,
			CompanyLastSuccess: r.CompanyLastSuccess,
		}
	}
	return jobs
}

// Run recomputes every flag and replaces the stored set. It is cheap
// (pure Go over ~10^4 rows) and safe to call after any import or fetch.
func Run(ctx context.Context, st *store.Store, now time.Time) (Result, error) {
	mu.Lock()
	defer mu.Unlock()
	res := Result{Counts: map[string]int{}}
	rows, err := st.QualityJobRows(ctx)
	if err != nil {
		return res, err
	}
	jobs := ruleJobs(rows)
	res.Jobs = len(jobs)
	shown := make([]quality.Job, 0, len(jobs)) // the user has decided about a hidden copy
	for i, r := range rows {
		if !r.Hidden {
			shown = append(shown, jobs[i])
		}
	}
	groups := quality.FindDuplicates(shown)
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
	closed, err := CloseOldStale(ctx, st, now)
	res.Closed = closed
	return res, err
}

// StaleDue keeps the candidates whose posted_at is known and older than
// quality.StaleAfter: jobs merely missing from a board scan (posted recently
// or with an unknown date) stay open, and so does one whose deadline is to come.
func StaleDue(cands []store.CloseCandidate, now time.Time) []store.CloseCandidate {
	var due []store.CloseCandidate
	for _, c := range cands {
		if p := model.ParseTime(c.PostedAt); !p.IsZero() && now.Sub(p) > quality.StaleAfter && !quality.StillOpen(c.DeadlineAt, now) {
			due = append(due, c)
		}
	}
	return due
}

// CloseOldStale marks as closed the jobs that are old, stale and untouched by
// the user. Saved/tracked/applied rows are left alone (the store re-checks
// them in the guarded update). Returns the number of jobs newly closed.
func CloseOldStale(ctx context.Context, st *store.Store, now time.Time) (int, error) {
	cands, err := st.CloseCandidates(ctx, quality.CodeStale)
	if err != nil {
		return 0, err
	}
	return st.CloseGuarded(ctx, StaleDue(cands, now), quality.CodeStale)
}
