package store

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func r16Store(t *testing.T) (*Store, []int64) {
	t.Helper()
	st, err := Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var jobs []model.Job
	for _, id := range []string{"a", "b"} {
		jobs = append(jobs, model.Job{Source: "greenhouse", SourceID: id, CompanySlug: "acme", Company: "Acme", Title: map[string]string{"a": "Go Intern", "b": "Data Analyst"}[id],
			URL: "https://example.com/" + id, CanonicalKey: "k" + id, DeadlineAt: "2026-12-31T20:59:59Z", DescriptionText: "text " + id})
	}
	ids, _, err := st.UpsertJobs(context.Background(), "2026-12-20T10:00:00Z", jobs)
	if err != nil {
		t.Fatal(err)
	}
	if ids[0] == ids[1] {
		t.Fatal("fixture: one row")
	}
	return st, ids
}

// The stale banner counts copies that no list and no "Match again" can reach.
func TestBughuntR16BStaleBannerCountsMergedCopy(t *testing.T) {
	ctx := context.Background()
	st, ids := r16Store(t)
	st.SetSetting(ctx, SettingProfileVersion, "v1")
	for _, id := range ids {
		if err := st.SaveMatch(ctx, id, MatchRecord{Status: model.MatchPrefiltered, Profile: "v1", At: "2026-12-20T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-20T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	st.SetSetting(ctx, SettingProfileVersion, "v2")
	all, err := st.JobIDs(ctx, model.JobFilter{States: []model.UserState{"new", "saved", "preparing", "applied", "interview", "offer", "rejected", "hidden"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range all { // what "Match again" does with the widest filter
		st.SaveMatch(ctx, id, MatchRecord{Status: model.MatchPrefiltered, Profile: "v2", At: "2026-12-20T12:00:00Z"})
	}
	if _, stale, err := st.MatchCounts(ctx, true); err != nil || stale != 0 {
		t.Fatalf("stale = %d after matching every visible job again (err %v)", stale, err)
	}
}

func TestBughuntR16BMergeKeepsInterviewPrep(t *testing.T) {
	ctx := context.Background()
	st, ids := r16Store(t)
	if err := st.PutPrep(ctx, PrepRow{JobID: ids[1], Data: `{"questions":[]}`}); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-20T11:00:00Z"); err != nil {
		return // refusing is fine
	}
	if _, err := st.GetPrep(ctx, ids[0]); err != nil {
		t.Fatalf("the job that stays visible has no interview prep: %v", err)
	}
}

func TestBughuntR16BApplicationsUseOwnDeadline(t *testing.T) {
	ctx := context.Background()
	st, ids := r16Store(t)
	if _, err := st.db.Exec(`INSERT INTO applications(job_id, status, lang, created_at, updated_at) VALUES (?, 'draft', 'en', '2026-12-20T10:00:00Z', '2026-12-20T10:00:00Z')`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StatePreparing); err != nil {
		t.Fatal(err)
	}
	const own = "2026-12-24T09:00:00Z"
	if err := st.SaveTracking(ctx, ids[0], model.TrackingUpdate{DeadlineAt: own}); err != nil {
		t.Fatal(err)
	}
	tr, _ := st.ListTracked(ctx)
	apps, err := st.ListApplications(ctx)
	if err != nil || len(apps) != 1 || len(tr) != 1 {
		t.Fatal(err, apps, tr)
	}
	if apps[0].DeadlineAt != tr[0].Deadline {
		t.Fatalf("applications list says %s, tracker says %s", apps[0].DeadlineAt, tr[0].Deadline)
	}
}

func TestBughuntR16BMergeRefusalNamesStateInUILanguage(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.TR)
	ctx := context.Background()
	st, ids := r16Store(t)
	st.SetUserState(ctx, ids[1], model.StateApplied)
	err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-20T11:00:00Z")
	if err == nil || strings.Contains(err.Error(), "applied") {
		t.Fatalf("Turkish message holds the raw state: %v", err)
	}
}

func TestBughuntR16BMergeRefusalForUntrackedJobWithNote(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.TR)
	ctx := context.Background()
	st, ids := r16Store(t)
	if err := st.SaveTracking(ctx, ids[1], model.TrackingUpdate{Notes: "x"}); err != nil {
		t.Fatal(err)
	}
	err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-20T11:00:00Z")
	if err == nil || strings.Contains(err.Error(), "(new)") {
		t.Fatalf("Turkish message holds the raw state: %v", err)
	}
}
