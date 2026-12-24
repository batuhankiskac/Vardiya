package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A corrected city counts instead of the posting's own text, as in matching.
func TestPlaceFilterFollowsCorrectedCity(t *testing.T) {
	s := openTest(t)
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{
		job("acme", "Backend Engineer", "İstanbul", model.EmploymentFullTime, model.RemoteOnsite, "1")}); err != nil {
		t.Fatal(err)
	}
	count := func(city string) int {
		l, err := s.ListJobs(ctx, model.JobFilter{Places: []string{city}}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		return l.Total
	}
	if count("İstanbul") != 1 {
		t.Fatal("setup: not found by its own city")
	}
	all, err := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserField(ctx, all.Items[0].ID, "city", "Ankara"); err != nil {
		t.Fatal(err)
	}
	if a, i := count("Ankara"), count("İstanbul"); a != 1 || i != 0 {
		t.Fatalf("Ankara %d, İstanbul %d; want 1, 0", a, i)
	}
}
