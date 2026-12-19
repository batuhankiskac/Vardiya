package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func staleTestJob(t *testing.T, s *Store, title, postedAt string) int64 {
	t.Helper()
	j := job("Acme", title, "İstanbul", model.EmploymentInternship, model.RemoteOnsite, title)
	j.PostedAt = postedAt
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{j})
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

func TestHideStaleFilter(t *testing.T) {
	s := openTest(t)
	staleID := staleTestJob(t, s, "Stale Intern", "2026-01-01T00:00:00Z")
	cleanID := staleTestJob(t, s, "Fresh Intern", "2026-12-01T00:00:00Z")
	suspiciousID := staleTestJob(t, s, "Scam Intern", "2026-12-01T00:00:00Z")
	if err := s.ReplaceFlags(ctx, map[int64][]model.JobFlag{
		staleID: {model.JobFlag{Code: "stale", Detail: "old"}},
		suspiciousID: {
			model.JobFlag{Code: "suspicious", Detail: "scam"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil || all.Total != 3 {
		t.Fatalf("all = %d, %v", all.Total, err)
	}
	hidden, err := s.ListJobs(ctx, model.JobFilter{HideStale: true}, model.Page{})
	if err != nil || hidden.Total != 2 {
		t.Fatalf("hide stale = %d, %v", hidden.Total, err)
	}
	for _, it := range hidden.Items {
		if it.ID == staleID {
			t.Fatal("HideStale returned the stale job")
		}
	}
	both, err := s.ListJobs(ctx, model.JobFilter{HideStale: true, HideSuspicious: true}, model.Page{})
	if err != nil || both.Total != 1 || both.Items[0].ID != cleanID {
		t.Fatalf("hide stale+suspicious = %+v, %v", both, err)
	}
	_ = suspiciousID
}

func TestCloseOldStaleJobsConservative(t *testing.T) {
	s := openTest(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old90 := model.FormatTime(now.Add(-90 * 24 * time.Hour))
	old30 := model.FormatTime(now.Add(-30 * 24 * time.Hour))

	closeID := staleTestJob(t, s, "Old New", old90)
	recentID := staleTestJob(t, s, "Recent", old30)
	noPostedID := staleTestJob(t, s, "No Posted", "")
	savedID := staleTestJob(t, s, "Saved Old", old90)
	trackedID := staleTestJob(t, s, "Tracked Old", old90)
	appliedID := staleTestJob(t, s, "Applied Old", old90)
	noFlagID := staleTestJob(t, s, "Old No Flag", old90)
	alreadyClosedID := staleTestJob(t, s, "Already Closed", old90)

	for _, id := range []int64{savedID} {
		if err := s.SetUserState(ctx, id, model.StateSaved); err != nil {
			t.Fatal(err)
		}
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
		flags[id] = append(flags[id], model.JobFlag{Code: "stale", Detail: "old"})
	}
	if err := s.ReplaceFlags(ctx, flags); err != nil {
		t.Fatal(err)
	}

	n, err := s.CloseOldStaleJobs(ctx, now)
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
	if n, err := s.CloseOldStaleJobs(ctx, now); err != nil || n != 0 {
		t.Fatalf("second close = %d, %v", n, err)
	}
}

func TestCloseOldStaleJobsGuardCheckIsAtomic(t *testing.T) {
	s := openTest(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old90 := model.FormatTime(now.Add(-90 * 24 * time.Hour))
	trackedID := staleTestJob(t, s, "Tracked In Gap", old90)
	appliedID := staleTestJob(t, s, "Applied In Gap", old90)
	untouchedID := staleTestJob(t, s, "Untouched", old90)
	flags := map[int64][]model.JobFlag{}
	for _, id := range []int64{trackedID, appliedID, untouchedID} {
		flags[id] = []model.JobFlag{{Code: "stale", Detail: "old"}}
	}
	if err := s.ReplaceFlags(ctx, flags); err != nil {
		t.Fatal(err)
	}

	// Simulate a user saving tracking and an application in the gap between
	// candidate selection and the guarded UPDATE.
	n, err := s.closeOldStaleJobs(ctx, now, func() error {
		if err := s.SaveTracking(ctx, trackedID, model.TrackingUpdate{Notes: "kaydedildi"}); err != nil {
			return err
		}
		_, err := s.DB().Exec(`INSERT INTO applications(job_id, created_at, updated_at) VALUES (?, ?, ?)`,
			appliedID, "2026-12-19T12:00:00Z", "2026-12-19T12:00:00Z")
		return err
	})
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

func TestPlacesLevelsHideSeniorFilter(t *testing.T) {
	s := openTest(t)
	mk := func(city, title string, et model.EmploymentType, rem model.Remote, sen string) int64 {
		j := job("Acme", title, city, et, rem, title)
		j.Seniority = sen
		ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	ist := mk("İstanbul", "Intern A", model.EmploymentInternship, model.RemoteOnsite, "intern")
	ber := mk("Berlin", "Intern B", model.EmploymentInternship, model.RemoteOnsite, "")
	rem := mk("", "Remote Grad", model.EmploymentNewGrad, model.RemoteRemote, "junior")
	sen := mk("İstanbul", "Senior Dev", model.EmploymentFullTime, model.RemoteOnsite, "senior")
	ids := func(f model.JobFilter) map[int64]bool {
		r, err := s.ListJobs(ctx, f, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		m := map[int64]bool{}
		for _, it := range r.Items {
			m[it.ID] = true
		}
		return m
	}
	got := ids(model.JobFilter{Places: []string{"İstanbul", "remote"}})
	if !got[ist] || !got[rem] || !got[sen] || got[ber] {
		t.Fatalf("places = %v", got)
	}
	asc := mk("Istanbul", "Intern C", model.EmploymentInternship, model.RemoteOnsite, "")
	got = ids(model.JobFilter{Places: []string{"İstanbul"}})
	if !got[ist] || !got[asc] || got[ber] {
		t.Fatalf("folded place = %v", got)
	}
	got = ids(model.JobFilter{Places: []string{"İstanbul"}, HideSenior: true})
	if !got[ist] || got[sen] {
		t.Fatalf("hide senior = %v", got)
	}
	got = ids(model.JobFilter{Levels: []string{"junior"}})
	if len(got) != 2 || !got[rem] || !got[ist] {
		t.Fatalf("junior level = %v", got)
	}
	got = ids(model.JobFilter{Levels: []string{"new_grad"}, Places: []string{"remote"}})
	if len(got) != 1 || !got[rem] {
		t.Fatalf("levels+places = %v", got)
	}
}

func TestLevelsSenioritySlugsAndSeniorityFilter(t *testing.T) {
	s := openTest(t)
	mk := func(title string, et model.EmploymentType, sen string) int64 {
		j := job("Acme", title, "İstanbul", et, model.RemoteOnsite, title)
		j.Seniority = sen
		ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	intern := mk("Stajyer", model.EmploymentInternship, "intern")
	jun := mk("Junior Muhasebe", model.EmploymentFullTime, "junior")
	mid := mk("Muhasebe Uzmanı", model.EmploymentFullTime, "mid")
	sen := mk("Kıdemli Hemşire", model.EmploymentFullTime, "senior")
	mgr := mk("Satış Müdürü", model.EmploymentFullTime, "manager")
	dir := mk("Finans Direktörü", model.EmploymentFullTime, "director")
	unk := mk("Hemşire", model.EmploymentFullTime, "")
	ids := func(f model.JobFilter) map[int64]bool {
		r, err := s.ListJobs(ctx, f, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		m := map[int64]bool{}
		for _, it := range r.Items {
			m[it.ID] = true
		}
		return m
	}
	got := ids(model.JobFilter{Levels: []string{"mid", "manager"}})
	if len(got) != 2 || !got[mid] || !got[mgr] {
		t.Fatalf("mid+manager levels = %v", got)
	}
	got = ids(model.JobFilter{Levels: []string{"internship", "director"}})
	if len(got) != 2 || !got[intern] || !got[dir] {
		t.Fatalf("internship+director levels = %v", got)
	}
	got = ids(model.JobFilter{Levels: []string{"junior", "senior", "lead"}})
	if len(got) != 3 || !got[intern] || !got[jun] || !got[sen] {
		t.Fatalf("junior+senior+lead levels = %v", got)
	}
	// Seniority keeps the wanted levels plus unknown seniority.
	got = ids(model.JobFilter{Seniority: []string{"mid", "senior", "bogus"}})
	if len(got) != 3 || !got[mid] || !got[sen] || !got[unk] {
		t.Fatalf("seniority filter = %v", got)
	}
}

func TestRemotePlaceUsesHomeCountry(t *testing.T) {
	s := openTest(t)
	mk := func(title, country, loc string) int64 {
		j := job("Acme", title, "", model.EmploymentFullTime, model.RemoteRemote, title)
		j.Country, j.LocationText = country, loc
		ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	tr := mk("A", "TR", "Remote - Türkiye")
	de := mk("B", "DE", "Remote - Germany")
	eu := mk("C", "NL", "Remote, Europe")
	us := mk("D", "US", "Remote - United States")
	ids := func(home string) map[int64]bool {
		r, err := s.ListJobs(ctx, model.JobFilter{Places: []string{"remote"}, HomeCountry: home}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		m := map[int64]bool{}
		for _, it := range r.Items {
			m[it.ID] = true
		}
		return m
	}
	if got := ids(""); len(got) != 2 || !got[tr] || !got[eu] {
		t.Fatalf("default home TR = %v", got)
	}
	if got := ids("de"); len(got) != 2 || !got[de] || !got[eu] {
		t.Fatalf("home DE = %v", got)
	}
	if got := ids("US"); len(got) != 1 || !got[us] {
		t.Fatalf("home US = %v", got)
	}
}
