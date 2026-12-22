package autopilot

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Today shows the posting's deadline although the user corrected it.
func TestBughuntR16BTodayMatchUsesOwnDeadline(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	ids, _, err := st.UpsertJobs(ctx, "2026-12-20T10:00:00Z", []model.Job{{Source: "greenhouse", SourceID: "a", CompanySlug: "acme", Company: "Acme",
		Title: "Go Intern", URL: "https://example.com/a", DeadlineAt: "2026-12-31T20:59:59Z"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveMatch(ctx, ids[0], store.MatchRecord{Status: model.MatchRanked, Score: 80, At: "2026-12-20T10:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	st.SetUserState(ctx, ids[0], model.StateSaved)
	const own = "2026-12-24T09:00:00Z"
	if err := st.SaveTracking(ctx, ids[0], model.TrackingUpdate{DeadlineAt: own}); err != nil {
		t.Fatal(err)
	}
	m, err := TopMatches(ctx, st, "", 60, 10, false, now)
	if err != nil || len(m) != 1 {
		t.Fatal(err, m)
	}
	if m[0].Deadline != own {
		t.Fatalf("Today shows %s, the user's deadline is %s", m[0].Deadline, own)
	}
}
