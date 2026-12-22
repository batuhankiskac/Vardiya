package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// B was merged into A. A's own posting disappears, B's is still online: the
// kept row is the only visible one and must stay open.
func TestBughuntR8BMergedCopyKeepsJobOpen(t *testing.T) {
	s := openTest(t)
	a := job("acme", "Backend Developer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "a1")
	b := job("acme-tr", "Backend Developer", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "b1")
	for slug, j := range map[string]model.Job{"acme": a, "acme-tr": b} {
		if _, err := s.ApplyFetch(ctx, slug, "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	var ida, idb int64
	s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'acme'`).Scan(&ida)
	s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'acme-tr'`).Scan(&idb)
	if err := s.MergeJobs(ctx, idb, ida, "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-02T00:00:00Z", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyFetch(ctx, "acme-tr", "2026-12-02T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	j, err := s.GetJob(ctx, ida)
	if err != nil {
		t.Fatal(err)
	}
	active := 0
	for _, p := range j.Postings {
		if p.Active {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("setup: %+v", j.Postings)
	}
	list, _ := s.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if j.Closed || len(list.Items) != 1 {
		t.Errorf("kept job closed=%v with an active posting; open jobs listed = %d", j.Closed, len(list.Items))
	}
}
