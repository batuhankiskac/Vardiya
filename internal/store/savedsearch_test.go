package store

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func seedJobs(t *testing.T, s *Store, seenAt string, jobs ...model.Job) {
	t.Helper()
	if _, _, err := s.UpsertJobs(ctx, seenAt, jobs); err != nil {
		t.Fatal(err)
	}
}

func TestSavedSearchPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	f := model.JobFilter{Cities: []string{"İstanbul"}, Types: []model.EmploymentType{model.EmploymentInternship}, Query: "yazılım", HideClosed: true, Sort: "first_seen", MinScore: 40}
	created, err := s.CreateSavedSearch(ctx, "  İstanbul yazılım stajları ", f)
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "İstanbul yazılım stajları" || created.ID == 0 {
		t.Fatalf("created = %+v", created)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.ListSavedSearches(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	got := list[0].Filter
	if len(got.Cities) != 1 || got.Cities[0] != "İstanbul" || got.Query != "yazılım" || got.Sort != "first_seen" || got.MinScore != 40 || !got.HideClosed {
		t.Fatalf("filter lost on reopen: %+v", got)
	}
	// Slices absent from the stored filter come back non-nil (UI contract).
	if got.Sources == nil || got.States == nil || got.RoleCategories == nil {
		t.Fatalf("nil slices in %+v", got)
	}

	if err := s.RenameSavedSearch(ctx, created.ID, "Stajlar"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameSavedSearch(ctx, created.ID, "  "); err != ErrSavedSearchName {
		t.Fatalf("empty rename err = %v", err)
	}
	if _, err := s.CreateSavedSearch(ctx, "", f); err != ErrSavedSearchName {
		t.Fatalf("empty create err = %v", err)
	}
	if err := s.DeleteSavedSearch(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListSavedSearches(ctx); len(list) != 0 {
		t.Fatalf("not deleted: %v", list)
	}
}

func TestSavedSearchNewSinceLastViewed(t *testing.T) {
	s := openTest(t)
	seedJobs(t, s, "2026-12-10T10:00:00Z",
		job("Acme", "Backend Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1"),
		job("Acme", "Data Intern", "Ankara", model.EmploymentInternship, model.RemoteOnsite, "2"))
	ss, err := s.CreateSavedSearch(ctx, "İstanbul", model.JobFilter{Cities: []string{"İstanbul"}, HideClosed: true})
	if err != nil {
		t.Fatal(err)
	}
	// Created "now" (real clock, after the 2026-12-10 seed): nothing new yet.
	if ss.Total != 1 || ss.New != 0 {
		t.Fatalf("fresh view = total %d new %d", ss.Total, ss.New)
	}
	// Pin the viewed time in the past, then a later fetch brings two matching jobs and one elsewhere.
	if err := s.markSavedSearchViewedAt(ctx, ss.ID, "2026-12-11T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	seedJobs(t, s, "2026-12-12T09:00:00Z",
		job("Beta", "Frontend Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "3"),
		job("Gamma", "SRE Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "4"),
		job("Delta", "QA Intern", "Ankara", model.EmploymentInternship, model.RemoteOnsite, "5"))
	got, err := s.SavedSearch(ctx, ss.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 3 || got.New != 2 {
		t.Fatalf("after fetch = total %d new %d, want 3/2", got.Total, got.New)
	}
	// Opening the view resets the badge but keeps the total.
	if err := s.MarkSavedSearchViewed(ctx, ss.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SavedSearch(ctx, ss.ID)
	if got.Total != 3 || got.New != 0 {
		t.Fatalf("after view = total %d new %d, want 3/0", got.Total, got.New)
	}
	// An unknown id is an error, not a silent no-op.
	if err := s.MarkSavedSearchViewed(ctx, 999); err == nil {
		t.Fatal("expected error for unknown id")
	}
}

func TestSavedSearchCorruptFallbackAndOldFilter(t *testing.T) {
	s := openTest(t)
	// Corrupt JSON falls back to the default hide flags including hideStale.
	if _, err := s.DB().Exec(`INSERT INTO saved_searches(name, filter, created_at, last_viewed_at, sort) VALUES (?, ?, ?, ?, 0)`,
		"Bozuk", "{bad json", "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// A saved filter from before hideStale existed keeps the zero value.
	if _, err := s.DB().Exec(`INSERT INTO saved_searches(name, filter, created_at, last_viewed_at, sort) VALUES (?, ?, ?, ?, 1)`,
		"Eski", `{"hideClosed":true,"sort":"newest"}`, "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSavedSearches(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %v, %v", list, err)
	}
	byName := map[string]model.JobFilter{}
	for _, v := range list {
		byName[v.Name] = v.Filter
	}
	bad := byName["Bozuk"]
	if !bad.HideClosed || !bad.HideStale {
		t.Errorf("corrupt fallback = %+v, want hideClosed and hideStale", bad)
	}
	if byName["Eski"].HideStale {
		t.Errorf("old saved filter gained hideStale: %+v", byName["Eski"])
	}
}

// v0.8: stored views naming the legacy "business" category are rewritten on
// open, and a filter sent with it still works.
func TestSavedSearchLegacyBusinessMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO saved_searches(name, filter, created_at, last_viewed_at, sort)
		VALUES ('eski', '{"roleCategories":["software","business"],"cities":["Ankara"]}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 0)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var raw string
	if err := s.DB().QueryRowContext(ctx, `SELECT filter FROM saved_searches`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSavedSearches(ctx)
	got := list[0].Filter.RoleCategories
	want := []string{"software", "finance-accounting", "sales-marketing", "hr-admin", "operations-logistics", "customer-service", "legal"}
	if strings.Contains(raw, `"business"`) || strings.Join(got, ",") != strings.Join(want, ",") || list[0].Filter.Cities[0] != "Ankara" {
		t.Fatalf("raw %s, roles %v", raw, got)
	}
}
