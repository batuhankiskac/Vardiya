package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A run without a usable provider leaves the jobs pre-filtered: the Today
// screen no longer counted them and offered no scoring.
func TestBughuntR38DPrefilteredJobsHaveNoScore(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(id, text string) model.Job {
		return model.Job{Source: "lever", CanonicalKey: id, SourceID: id, Company: "Acme", CompanySlug: "acme", Title: "Nurse " + id, URL: "https://example.com/" + id, DescriptionText: text}
	}
	const text = "Nurse wanted for the night shift in our hospital."
	ids, _, err := st.UpsertJobs(ctx, "2026-12-24T08:00:00Z", []model.Job{mk("new", text), mk("pre", text+" A"), mk("ranked", text+" B"), mk("out", text+" C"), mk("empty", "")})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range map[int]string{1: model.MatchPrefiltered, 2: model.MatchRanked, 3: model.MatchFilteredOut, 4: model.MatchPrefiltered} {
		if err := st.SaveMatch(ctx, ids[i], MatchRecord{Status: s, At: "2026-12-24T08:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	got, total, err := st.UnscoredIDs(ctx, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(got) != 2 || got[0] != ids[1] || got[1] != ids[0] {
		t.Errorf("unscored = %v (%d), want %v", got, total, []int64{ids[1], ids[0]})
	}
}
