package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var ctx = context.Background()

func job(company, title, city string, et model.EmploymentType, remote model.Remote, id string) model.Job {
	key := company + "|" + title + "|" + city
	return model.Job{
		CanonicalKey: key, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: title,
		Company: company, CompanySlug: company, City: city, Country: map[string]string{"İstanbul": "TR", "Ankara": "TR", "Berlin": "DE"}[city],
		Remote: remote, EmploymentType: et, LocationText: city, DescriptionText: "Go ve React bilen " + title,
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}},
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		s, err := Open(filepath.Join(dir, "v.db"))
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.SchemaVersion(ctx)
		if err != nil || v != KnownSchemaVersion() {
			t.Fatalf("version = %d, %v", v, err)
		}
		s.Close()
	}
}

func TestSyncCompanies(t *testing.T) {
	s := openTest(t)
	a := model.Company{Slug: "a", Name: "A", ATS: model.ATSLever, Board: "a", Countries: []string{"TR"}}
	b := model.Company{Slug: "b", Name: "B", ATS: model.ATSAshby, Board: "b"}
	if err := s.SyncCompanies(ctx, []model.Company{a, b}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordFetch(ctx, "a", FetchRecord{StartedAt: "2026-12-16T10:00:00Z", ETag: `"e"`}); err != nil {
		t.Fatal(err)
	}
	// b dropped from the list: disabled, not deleted; a keeps its health.
	if err := s.SyncCompanies(ctx, []model.Company{a}); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Companies(ctx)
	if len(list) != 1 || list[0].Slug != "a" || len(list[0].Countries) != 1 {
		t.Fatalf("companies: %+v", list)
	}
	if etag, _, _ := s.Validators(ctx, "a"); etag != `"e"` {
		t.Errorf("etag lost on resync: %q", etag)
	}
	st, _ := s.SourceStatuses(ctx)
	if len(st) != 1 || st[0].LastSuccessAt != "2026-12-16T10:00:00Z" || st[0].LastError != "" {
		t.Errorf("status: %+v", st)
	}
	s.RecordFetch(ctx, "a", FetchRecord{StartedAt: "2026-12-16T11:00:00Z", Err: fmt.Errorf("HTTP 500")})
	st, _ = s.SourceStatuses(ctx)
	if st[0].LastError != "HTTP 500" || st[0].LastSuccessAt != "2026-12-16T10:00:00Z" || st[0].LastFetchAt != "2026-12-16T11:00:00Z" {
		t.Errorf("error status: %+v", st[0])
	}
}

func TestApplyFetchLifecycle(t *testing.T) {
	s := openTest(t)
	s.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "acme", ATS: model.ATSLever, Board: "acme"}})
	j1 := job("acme", "Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1")
	j2 := job("acme", "Backend", "Berlin", model.EmploymentFullTime, model.RemoteRemote, "2")

	r, err := s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j1, j2})
	if err != nil || r.Inserted != 2 || r.Closed != 0 {
		t.Fatalf("first fetch: %+v %v", r, err)
	}
	list, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	id1 := list.Items[0].ID
	for _, it := range list.Items {
		if it.Title == "Intern" {
			id1 = it.ID
		}
	}
	if err := s.SetUserState(ctx, id1, model.StateSaved); err != nil {
		t.Fatal(err)
	}

	// Second fetch (same second as the first one is fine): only j1 is left.
	j1.Title = "Intern" // unchanged key
	r, err = s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j1})
	if err != nil || r.Inserted != 0 || r.Updated != 1 || r.Closed != 1 {
		t.Fatalf("second fetch: %+v %v", r, err)
	}
	got, err := s.GetJob(ctx, id1)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserState != model.StateSaved || got.FirstSeenAt != "2026-12-01T00:00:00Z" || got.Closed {
		t.Errorf("kept job: %+v", got)
	}
	open, _ := s.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if open.Total != 1 {
		t.Errorf("open jobs = %d, want 1", open.Total)
	}

	// Third fetch at a later time: j2 is back -> reopened, first_seen kept.
	r, err = s.ApplyFetch(ctx, "acme", "2026-12-05T00:00:00Z", []model.Job{j1, j2})
	if err != nil || r.Inserted != 0 || r.Closed != 0 {
		t.Fatalf("third fetch: %+v %v", r, err)
	}
	all, _ := s.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{})
	if all.Total != 2 {
		t.Errorf("reopened total = %d", all.Total)
	}
	got, _ = s.GetJob(ctx, id1)
	if got.LastSeenAt != "2026-12-05T00:00:00Z" || got.FirstSeenAt != "2026-12-01T00:00:00Z" {
		t.Errorf("seen times: %q %q", got.FirstSeenAt, got.LastSeenAt)
	}

	// 304: everything open stays open and moves last_seen.
	if err := s.TouchCompany(ctx, "acme", "2026-12-06T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetJob(ctx, id1)
	if got.LastSeenAt != "2026-12-06T00:00:00Z" {
		t.Errorf("touch: %q", got.LastSeenAt)
	}
	st, _ := s.Stats(ctx)
	if st.Open != 2 || st.Internships != 1 || st.Turkey != 1 || st.Remote != 1 {
		t.Errorf("stats: %+v", st)
	}
}

func TestMergedPostingsKeepJobOpen(t *testing.T) {
	s := openTest(t)
	j := job("acme", "Backend", "Berlin", model.EmploymentFullTime, model.RemoteUnknown, "1")
	j.Postings = append(j.Postings, model.Posting{Source: model.ATSLever, SourceID: "2", URL: "https://x/2"})
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	// Next listing only has posting 2; the job must stay open.
	j.Postings = []model.Posting{{Source: model.ATSLever, SourceID: "2", URL: "https://x/2"}}
	r, err := s.ApplyFetch(ctx, "acme", "2026-12-02T00:00:00Z", []model.Job{j})
	if err != nil || r.Closed != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	list, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	full, _ := s.GetJob(ctx, list.Items[0].ID)
	if len(full.Postings) != 2 || full.Postings[0].SourceID != "2" || !full.Postings[0].Active || full.Postings[1].Active {
		t.Errorf("postings: %+v", full.Postings)
	}
}

func TestListJobsFiltersFacetsPagination(t *testing.T) {
	s := openTest(t)
	var jobs []model.Job
	for i := range 30 {
		jobs = append(jobs, job("acme", fmt.Sprintf("Yazılım Mühendisi %02d", i), "İstanbul", model.EmploymentFullTime, model.RemoteHybrid, fmt.Sprint(i)))
	}
	jobs = append(jobs,
		job("acme", "Software Engineering Intern", "Ankara", model.EmploymentInternship, model.RemoteOnsite, "i1"),
		job("acme", "Data Intern", "Berlin", model.EmploymentInternship, model.RemoteRemote, "i2"),
	)
	for i := range jobs {
		jobs[i].PostedAt = fmt.Sprintf("2026-12-%02dT00:00:00Z", 1+i%28)
	}
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T00:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	other := job("beta", "Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "b1")
	other.Source = model.ATSGreenhouse
	other.Postings[0].Source = model.ATSGreenhouse
	s.ApplyFetch(ctx, "beta", "2026-12-16T00:00:00Z", []model.Job{other})

	// Pagination.
	p1, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{Offset: 0, Limit: 20})
	p2, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{Offset: 20, Limit: 20})
	if p1.Total != 33 || len(p1.Items) != 20 || len(p2.Items) != 13 {
		t.Fatalf("pagination: total=%d p1=%d p2=%d", p1.Total, len(p1.Items), len(p2.Items))
	}
	if p1.Items[0].PostedAt < p1.Items[19].PostedAt {
		t.Error("newest first expected")
	}

	// Type filter + facets: the type facet ignores its own constraint.
	f := model.JobFilter{Types: []model.EmploymentType{model.EmploymentInternship}}
	res, _ := s.ListJobs(ctx, f, model.Page{})
	if res.Total != 3 {
		t.Errorf("internships = %d", res.Total)
	}
	counts := map[string]int{}
	for _, fc := range res.Facets.Types {
		counts[fc.Value] = fc.Count
	}
	if counts["internship"] != 3 || counts["full_time"] != 30 {
		t.Errorf("type facet: %+v", res.Facets.Types)
	}
	cities := map[string]int{}
	for _, fc := range res.Facets.Cities {
		cities[fc.Value] = fc.Count
	}
	if cities["İstanbul"] != 1 || cities["Ankara"] != 1 || cities["Berlin"] != 1 {
		t.Errorf("city facet under internship filter: %+v", res.Facets.Cities)
	}

	// Combined filters.
	res, _ = s.ListJobs(ctx, model.JobFilter{Types: f.Types, Cities: []string{"İstanbul"}, Sources: []model.ATS{model.ATSGreenhouse}}, model.Page{})
	if res.Total != 1 || res.Items[0].CompanySlug != "beta" {
		t.Errorf("combined: %+v", res.Items)
	}
	res, _ = s.ListJobs(ctx, model.JobFilter{Remote: []model.Remote{model.RemoteRemote}, Countries: []string{"DE"}}, model.Page{})
	if res.Total != 1 || res.Items[0].Title != "Data Intern" {
		t.Errorf("remote+country: %+v", res.Items)
	}
	res, _ = s.ListJobs(ctx, model.JobFilter{Companies: []string{"beta"}}, model.Page{})
	if res.Total != 1 {
		t.Errorf("company filter: %d", res.Total)
	}
	var companyLabel string
	for _, fc := range res.Facets.Companies {
		if fc.Value == "acme" {
			companyLabel = fc.Label
		}
	}
	if companyLabel != "acme" {
		t.Errorf("company facet should list other companies too: %+v", res.Facets.Companies)
	}

	// Text search: folded, prefix, AND across words, operators inert.
	for q, want := range map[string]int{
		"muhendis":          30,
		"MÜHENDİSİ 07":      1,
		"intern":            3,
		"softw intern":      1,
		`"intern" OR NOT x`: 0,
		"react":             33,
		"   ":               33,
	} {
		res, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatalf("query %q: %v", q, err)
		}
		if res.Total != want {
			t.Errorf("query %q: %d, want %d", q, res.Total, want)
		}
	}

	// Hidden jobs disappear by default and show up when asked for.
	id := res.Items[0].ID
	s.SetUserState(ctx, id, model.StateHidden)
	res, _ = s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if res.Total != 32 {
		t.Errorf("after hide: %d", res.Total)
	}
	res, _ = s.ListJobs(ctx, model.JobFilter{States: []model.UserState{model.StateHidden}}, model.Page{})
	if res.Total != 1 || res.Items[0].ID != id {
		t.Errorf("hidden list: %+v", res.Items)
	}
	if err := s.SetUserState(ctx, id, "bogus"); err == nil {
		t.Error("invalid state accepted")
	}
	if err := s.SetUserState(ctx, 999999, model.StateSaved); err != ErrNotFound {
		t.Errorf("missing id: %v", err)
	}
}

func TestFTSQuery(t *testing.T) {
	cases := map[string]string{
		"":                 "",
		"Go":               `"go"*`,
		"Yazılım  Stajyer": `"yazilim"* "stajyer"*`,
		`a"b OR`:           `"a"* "b"* "or"*`,
	}
	for in, want := range cases {
		if got := FTSQuery(in); got != want {
			t.Errorf("FTSQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

// Migration 1101 hard-codes roles.All in SQL; keep them equal.
func TestMigration1101MatchesRolesAll(t *testing.T) {
	b, err := migrationFS.ReadFile("migrations/1101_profession_neutral_roles.sql")
	if err != nil {
		t.Fatal(err)
	}
	body := string(b)
	for _, c := range roles.All {
		if !strings.Contains(body, "'"+c+"'") {
			t.Errorf("migration 1101 misses %q", c)
		}
	}
}

func TestMigration1101ResetsLegacyRoles(t *testing.T) {
	s := openTest(t)
	j := job("acme", "Muhasebe Uzmanı", "Ankara", model.EmploymentFullTime, model.RemoteUnknown, "x")
	j.RoleCategory = "business"
	j.Seniority = "staff"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE jobs SET field_src = '{"role_category":"llm","city":"user"}'`); err != nil {
		t.Fatal(err)
	}
	b, _ := migrationFS.ReadFile("migrations/1101_profession_neutral_roles.sql")
	if _, err := s.DB().ExecContext(ctx, string(b)); err != nil {
		t.Fatal(err)
	}
	var role, sen, src string
	s.DB().QueryRowContext(ctx, `SELECT role_category, seniority, field_src FROM jobs`).Scan(&role, &sen, &src)
	if role != "" || sen != "senior" || strings.Contains(src, "role_category") || !strings.Contains(src, "city") {
		t.Fatalf("after 1101: role %q seniority %q src %s", role, sen, src)
	}
	if n, _ := s.BackfillRoleCategory(ctx); n != 1 {
		t.Fatalf("backfill = %d", n)
	}
	s.DB().QueryRowContext(ctx, `SELECT role_category FROM jobs`).Scan(&role)
	if role != "finance-accounting" {
		t.Fatalf("re-guessed role = %q", role)
	}
}
