package store

import (
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestWatchlistCRUDAndOpenCounts(t *testing.T) {
	s := openTest(t)
	if err := s.AddWatchedCompany(ctx, "  acme  ", "  Acme Corp  "); err != nil {
		t.Fatal(err)
	}
	// Re-adding with an empty name keeps the stored display name.
	if err := s.AddWatchedCompany(ctx, "acme", "   "); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatchedCompany(ctx, "beta", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatchedCompany(ctx, "   ", "x"); !errors.Is(err, ErrBadWatchlist) {
		t.Fatalf("empty slug add: %v", err)
	}
	if err := s.RemoveWatchedCompany(ctx, " "); !errors.Is(err, ErrBadWatchlist) {
		t.Fatalf("empty slug remove: %v", err)
	}

	j1 := job("acme", "Backend Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1")
	j2 := job("acme", "Data Intern", "Ankara", model.EmploymentInternship, model.RemoteOnsite, "2")
	ids, _, err := s.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{j1, j2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, ids[1]); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListWatchedCompanies(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[0].Slug != "acme" || list[0].Name != "Acme Corp" || list[0].OpenJobs != 1 || list[0].CreatedAt == "" {
		t.Errorf("acme row = %+v", list[0])
	}
	if list[1].Slug != "beta" || list[1].Name != "" || list[1].OpenJobs != 0 {
		t.Errorf("beta row = %+v", list[1])
	}
	if ok, err := s.IsWatchedCompany(ctx, " acme "); err != nil || !ok {
		t.Errorf("IsWatchedCompany(acme) = %v, %v", ok, err)
	}
	if ok, err := s.IsWatchedCompany(ctx, "gamma"); err != nil || ok {
		t.Errorf("IsWatchedCompany(gamma) = %v, %v", ok, err)
	}
	if err := s.RemoveWatchedCompany(ctx, " acme "); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWatchedCompany(ctx, "acme"); err != nil {
		t.Fatalf("removing an absent watch must be a no-op: %v", err)
	}
	list, _ = s.ListWatchedCompanies(ctx)
	if len(list) != 1 || list[0].Slug != "beta" {
		t.Fatalf("after remove = %+v", list)
	}
}

func TestNewWatchedJobs(t *testing.T) {
	s := openTest(t)
	if err := s.AddWatchedCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatchedCompany(ctx, EmployerSlug("Beta Co"), ""); err != nil {
		t.Fatal(err)
	}
	mk := func(slug, title, seen string) int64 {
		j := job(slug, title, "İstanbul", model.EmploymentInternship, model.RemoteOnsite, title)
		if slug == "beta" {
			j.Company = "Beta Co"
		}
		ids, _, err := s.UpsertJobs(ctx, seen, []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	mk("acme", "old", "2026-12-01T00:00:00Z")
	since := "2026-12-10T00:00:00Z"
	first := mk("acme", "new", since)
	closed := mk("acme", "closed", "2026-12-11T00:00:00Z")
	beta := mk("beta", "beta role", "2026-12-12T00:00:00Z")
	mk("gamma", "unwatched", "2026-12-13T00:00:00Z")
	last := mk("acme", "later", "2026-12-14T00:00:00Z")
	if _, err := s.DB().Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, closed); err != nil {
		t.Fatal(err)
	}
	got, err := s.NewWatchedJobs(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d jobs: %+v", len(got), got)
	}
	if got[0].ID != first || got[0].Title != "new" || got[0].WatchedName != "Acme" || got[0].CompanySlug != "acme" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].ID != beta || got[1].WatchedName != "Beta Co" || got[1].Company != "Beta Co" {
		t.Errorf("beta = %+v", got[1])
	}
	if got[2].ID != last || got[2].Title != "later" {
		t.Errorf("last = %+v", got[2])
	}
}
