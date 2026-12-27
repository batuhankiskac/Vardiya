package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "Match again" must reach every result the banner counts, also those the
// inbox filter does not show, and nothing else.
func TestBughuntR34DStaleIDsAreTheCountedOnes(t *testing.T) {
	ctx := context.Background()
	st, err := Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var jobs []model.Job
	for _, id := range []string{"stale", "partTime", "fresh", "hidden", "never"} {
		typ := "full_time"
		if id == "partTime" {
			typ = "part_time"
		}
		jobs = append(jobs, model.Job{Source: "greenhouse", SourceID: id, CompanySlug: "acme", Company: "Acme", Title: "Nurse " + id, EmploymentType: model.EmploymentType(typ),
			URL: "https://example.com/" + id, CanonicalKey: "k" + id, DescriptionText: "text " + id})
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-20T10:00:00Z", jobs)
	if err != nil {
		t.Fatal(err)
	}
	st.SetSetting(ctx, SettingProfileVersion, "v2")
	for i, v := range []string{"v1", "v1", "v2", "v1"} {
		if err := st.SaveMatch(ctx, ids[i], MatchRecord{Status: model.MatchPrefiltered, Profile: v, At: "2026-12-20T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetUserState(ctx, ids[3], "hidden"); err != nil {
		t.Fatal(err)
	}
	_, stale, err := st.MatchCounts(ctx, true)
	if err != nil || stale != 2 {
		t.Fatalf("stale = %d (err %v), want 2", stale, err)
	}
	got, err := st.StaleMatchIDs(ctx, true, 2000)
	if err != nil || len(got) != 2 || got[0] != ids[1] || got[1] != ids[0] {
		t.Fatalf("StaleMatchIDs = %v (err %v), want %v", got, err, []int64{ids[1], ids[0]})
	}
}
