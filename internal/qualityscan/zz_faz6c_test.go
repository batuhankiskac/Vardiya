package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Tests moved here from internal/store in FAZ 6C: they exercise the scan data
// path (store rows -> quality rules -> flag table), which lives in this
// package now that the store serves plain rows only.

func faz6cOpen(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// faz6cJob mirrors the old store test job builder: one lever posting per job.
func faz6cJob(company, title, city, id string) model.Job {
	return model.Job{
		CanonicalKey: company + "|" + title + "|" + city, Source: model.ATSLever, SourceID: id,
		URL: "https://x/" + id, Title: title, Company: company, CompanySlug: company, City: city,
		Remote: model.RemoteOnsite, EmploymentType: model.EmploymentInternship,
		DescriptionText: "Go ve React bilen " + title,
		Postings:        []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}},
	}
}

func faz6cStaleJob(t *testing.T, s *store.Store, title, postedAt string) int64 {
	t.Helper()
	j := faz6cJob("Acme", title, "İstanbul", title)
	j.PostedAt = postedAt
	ids, _, err := s.UpsertJobs(context.Background(), "2026-12-01T00:00:00Z", []model.Job{j})
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

// Moved from store TestCloseOldStaleJobsConservative: the age rule and the
// untouched guards, now orchestrated by this package.
func TestCloseOldStaleJobsConservative(t *testing.T) {
	ctx := context.Background()
	s := faz6cOpen(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old90 := model.FormatTime(now.Add(-90 * 24 * time.Hour))
	old30 := model.FormatTime(now.Add(-30 * 24 * time.Hour))

	closeID := faz6cStaleJob(t, s, "Old New", old90)
	recentID := faz6cStaleJob(t, s, "Recent", old30)
	noPostedID := faz6cStaleJob(t, s, "No Posted", "")
	savedID := faz6cStaleJob(t, s, "Saved Old", old90)
	trackedID := faz6cStaleJob(t, s, "Tracked Old", old90)
	appliedID := faz6cStaleJob(t, s, "Applied Old", old90)
	noFlagID := faz6cStaleJob(t, s, "Old No Flag", old90)
	alreadyClosedID := faz6cStaleJob(t, s, "Already Closed", old90)

	if err := s.SetUserState(ctx, savedID, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTracking(ctx, trackedID, model.TrackingUpdate{Notes: "takip"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO applications(job_id, created_at, updated_at) VALUES (?, ?, ?)`,
		appliedID, "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, alreadyClosedID); err != nil {
		t.Fatal(err)
	}

	flags := map[int64][]model.JobFlag{}
	for _, id := range []int64{closeID, recentID, noPostedID, savedID, trackedID, appliedID, alreadyClosedID} {
		flags[id] = append(flags[id], model.JobFlag{Code: quality.CodeStale, Detail: "old"})
	}
	if err := s.ReplaceFlags(ctx, flags); err != nil {
		t.Fatal(err)
	}

	n, err := CloseOldStale(ctx, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("closed = %d, want 1", n)
	}
	closedOf := func(id int64) bool {
		j, err := s.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return j.Closed
	}
	if !closedOf(closeID) {
		t.Error("90d old untouched new job was not closed")
	}
	for _, tc := range []struct {
		name string
		id   int64
		want bool
	}{
		{"recent posted", recentID, false},
		{"unknown posted", noPostedID, false},
		{"saved", savedID, false},
		{"tracked", trackedID, false},
		{"applied", appliedID, false},
		{"no stale flag", noFlagID, false},
		{"already closed", alreadyClosedID, true},
	} {
		if got := closedOf(tc.id); got != tc.want {
			t.Errorf("%s closed = %v, want %v", tc.name, got, tc.want)
		}
	}
	// A second run is a no-op.
	if n, err := CloseOldStale(ctx, s, now); err != nil || n != 0 {
		t.Fatalf("second close = %d, %v", n, err)
	}
}

// Moved from store TestCloseOldStaleJobsGuardCheckIsAtomic: the guarded
// UPDATE must re-check every mutable condition, so a user save that lands
// between candidate selection and the close wins.
func TestCloseOldStaleJobsGuardCheckIsAtomic(t *testing.T) {
	ctx := context.Background()
	s := faz6cOpen(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old90 := model.FormatTime(now.Add(-90 * 24 * time.Hour))
	trackedID := faz6cStaleJob(t, s, "Tracked In Gap", old90)
	appliedID := faz6cStaleJob(t, s, "Applied In Gap", old90)
	untouchedID := faz6cStaleJob(t, s, "Untouched", old90)
	flags := map[int64][]model.JobFlag{}
	for _, id := range []int64{trackedID, appliedID, untouchedID} {
		flags[id] = []model.JobFlag{{Code: quality.CodeStale, Detail: "old"}}
	}
	if err := s.ReplaceFlags(ctx, flags); err != nil {
		t.Fatal(err)
	}

	cands, err := s.CloseCandidates(ctx, quality.CodeStale)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a user saving tracking and an application in the gap between
	// candidate selection and the guarded UPDATE.
	if err := s.SaveTracking(ctx, trackedID, model.TrackingUpdate{Notes: "kaydedildi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO applications(job_id, created_at, updated_at) VALUES (?, ?, ?)`,
		appliedID, "2026-12-19T12:00:00Z", "2026-12-19T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	n, err := s.CloseGuarded(ctx, StaleDue(cands, now), quality.CodeStale)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("closed = %d, want 1 (only untouched)", n)
	}
	closedOf := func(id int64) bool {
		j, err := s.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return j.Closed
	}
	if closedOf(trackedID) {
		t.Error("job tracked in the gap was auto-closed")
	}
	if closedOf(appliedID) {
		t.Error("job with an application saved in the gap was auto-closed")
	}
	if !closedOf(untouchedID) {
		t.Error("untouched old stale job was not closed")
	}
}

// Moved from store TestBughuntR9AKeptOpenJobIsStale: the copy was seen in the
// last fetch, so the kept job is not stale.
func TestBughuntR9AKeptOpenJobIsStale(t *testing.T) {
	ctx := context.Background()
	s := faz6cOpen(t)
	a := faz6cJob("acme", "Backend Developer", "Ankara", "a1")
	b := faz6cJob("acme-tr", "Backend Developer", "Ankara", "b1")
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
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-08T00:00:00Z", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyFetch(ctx, "acme-tr", "2026-12-08T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO companies(slug, name, ats, board, last_success_at) VALUES ('acme','Acme','lever','acme','2026-12-08T00:00:00Z')
		ON CONFLICT(slug) DO UPDATE SET last_success_at = excluded.last_success_at`); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QualityJobRows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range ruleJobs(rows) {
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

// Moved from store TestBughuntR12BNotModifiedBoardIsNotStale: a job first
// seen on a feed and then taken over by the employer's own board is not
// stale while that board answers 304.
func TestBughuntR12BNotModifiedBoardIsNotStale(t *testing.T) {
	ctx := context.Background()
	st := faz6cOpen(t)
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acme"},
		{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "x"}}); err != nil {
		t.Fatal(err)
	}
	at := func(d int) string { return model.FormatTime(time.Date(2026, 12, 1+d, 0, 0, 0, 0, time.UTC)) }
	mkJob := func(src model.ATS, slug, id, key, title string) model.Job {
		return model.Job{CanonicalKey: key, Source: src, SourceID: id, URL: "https://" + slug + "/" + id, Title: title, Company: "Acme", CompanySlug: slug}
	}
	if _, _, err := st.UpsertJobs(ctx, at(0), []model.Job{mkJob(model.ATSRemotive, "remotive", "9", "acme|cook|izmir", "Cook")}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApplyFetch(ctx, "acme", at(1), []model.Job{mkJob(model.ATSGreenhouse, "acme", "1", "acme|cook|izmir", "Cook")}); err != nil {
		t.Fatal(err)
	}
	for d := 2; d < 20; d++ {
		if err := st.TouchCompany(ctx, "acme", at(d)); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"acme", "remotive"} {
			if err := st.RecordFetch(ctx, s, store.FetchRecord{StartedAt: at(d)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows, err := st.QualityJobRows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	jobs := ruleJobs(rows)
	if len(jobs) == 0 {
		t.Fatal("no jobs loaded")
	}
	for _, f := range quality.Assess(jobs[0], time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		if f.Code == quality.CodeStale {
			t.Errorf("flagged %s (last seen %s) though the board listed it today", f.Detail, jobs[0].LastSeenAt)
		}
	}
}
