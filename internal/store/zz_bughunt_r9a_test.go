package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
)

func r9aMerged(t *testing.T) (s *Store, ida, idb int64) {
	s = openTest(t)
	a := job("acme", "Backend Developer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "a1")
	b := job("acme-tr", "Backend Developer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "b1")
	for slug, j := range map[string]model.Job{"acme": a, "acme-tr": b} {
		if _, err := s.ApplyFetch(ctx, slug, "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'acme'`).Scan(&ida)
	s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'acme-tr'`).Scan(&idb)
	if err := s.MergeJobs(ctx, idb, ida, "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-08T00:00:00Z", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyFetch(ctx, "acme-tr", "2026-12-08T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	return s, ida, idb
}

// A's own posting is gone; only the merged copy B kept it open. After the merge
// is undone A has nothing online.
func TestBughuntR9AUnmergeLeavesClosedJobOpen(t *testing.T) {
	s, ida, idb := r9aMerged(t)
	if err := s.UnmergeJob(ctx, idb); err != nil {
		t.Fatal(err)
	}
	if j, _ := s.GetJob(ctx, ida); !j.Closed {
		t.Errorf("job without an active posting is open after the merge was undone: %+v", j.Postings)
	}
}

// The copy was seen in the last fetch, so the kept job is not stale.
func TestBughuntR9AKeptOpenJobIsStale(t *testing.T) {
	s, ida, _ := r9aMerged(t)
	if _, err := s.DB().Exec(`INSERT INTO companies(slug, name, ats, board, last_success_at) VALUES ('acme','Acme','lever','acme','2026-12-08T00:00:00Z')
		ON CONFLICT(slug) DO UPDATE SET last_success_at = excluded.last_success_at`); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.QualityJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		if j.ID != ida {
			continue
		}
		for _, f := range quality.Assess(j, time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)) {
			if f.Code == quality.CodeStale {
				t.Errorf("open job with a posting seen today flagged stale: %q (last seen %s)", f.Detail, j.LastSeenAt)
			}
		}
	}
}
