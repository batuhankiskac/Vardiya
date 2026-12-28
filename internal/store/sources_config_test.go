package store

import (
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestSourceConfigSurvivesSync(t *testing.T) {
	s := openTest(t)
	feed := model.Company{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed", Keywords: []string{"go", "intern"}, Queries: []string{"q1"}}
	if err := s.SyncCompanies(ctx, []model.Company{feed}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUserCompany(ctx, model.Company{Slug: "u-acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCompanyConfig(ctx, "remoteok", []string{"rust"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCompanyDisabled(ctx, "remoteok", true); err != nil {
		t.Fatal(err)
	}
	// A restart syncs the curated list again: user edits and user companies stay.
	if err := s.SyncCompanies(ctx, []model.Company{feed}); err != nil {
		t.Fatal(err)
	}
	all, err := s.SourceStatuses(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("statuses = %d, %v", len(all), err)
	}
	var got model.Company
	for _, st := range all {
		if st.Company.Slug == "remoteok" {
			got = st.Company
			if st.Kind != model.KindAggregator {
				t.Errorf("kind = %q", st.Kind)
			}
		}
	}
	if len(got.Keywords) != 1 || got.Keywords[0] != "rust" || len(got.Queries) != 0 || !got.Disabled {
		t.Errorf("user edits lost: %+v", got)
	}
	run, err := s.Companies(ctx)
	if err != nil || len(run) != 1 || run[0].Slug != "u-acme" || !run[0].UserAdded {
		t.Errorf("fetch-all list must skip the disabled source: %+v %v", run, err)
	}
	if _, err := s.Company(ctx, "remoteok"); err != nil {
		t.Errorf("a disabled source can still be fetched explicitly: %v", err)
	}
	if err := s.RemoveUserCompany(ctx, "remoteok"); !errors.Is(err, ErrBadSource) {
		t.Errorf("curated entries cannot be removed: %v", err)
	}
	if err := s.AddUserCompany(ctx, model.Company{Slug: "u-acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}); !errors.Is(err, ErrBadSource) {
		t.Errorf("duplicate slug: %v", err)
	}
	if err := s.RemoveUserCompany(ctx, "u-acme"); err != nil {
		t.Fatal(err)
	}
}

func TestExpireStaleClosesOnlyLongUnseenFeedJobs(t *testing.T) {
	s := openTest(t)
	if err := s.SyncCompanies(ctx, []model.Company{{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"}}); err != nil {
		t.Fatal(err)
	}
	mk := func(title, id string) model.Job {
		j := job("acme", title, "", model.EmploymentFullTime, model.RemoteRemote, id)
		j.CompanySlug, j.Source = "remoteok", model.ATSRemoteOK
		j.Postings = []model.Posting{{Source: model.ATSRemoteOK, SourceID: id, URL: "https://x/" + id}}
		return j
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-11-01T00:00:00Z", []model.Job{mk("Old", "1")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-15T00:00:00Z", []model.Job{mk("Fresh", "2")}); err != nil {
		t.Fatal(err)
	}
	n, err := s.ExpireStale(ctx, model.ATSRemoteOK, "remoteok", "2026-11-16T00:00:00Z", "2026-11-16T00:00:00Z", "2026-11-16T00:00:00Z")
	if err != nil || n != 1 {
		t.Fatalf("expired = %d, %v", n, err)
	}
	known, err := s.KnownSourceIDs(ctx, model.ATSRemoteOK, "remoteok")
	if err != nil || !known["1"] || !known["2"] {
		t.Errorf("known ids: %v %v", known, err)
	}
	var closed int
	s.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 1 AND title = 'Old'`).Scan(&closed)
	if closed != 1 {
		t.Errorf("old job must be closed")
	}
	s.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 1 AND title = 'Fresh'`).Scan(&closed)
	if closed != 0 {
		t.Errorf("fresh job must stay open")
	}
}
