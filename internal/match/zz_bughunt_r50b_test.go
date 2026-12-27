// file: internal/match/zz_bughunt_r50b_test.go
package match

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The deadline the user entered counts before the one read from the posting,
// here as on every other screen.
func TestR50FiltersUseTheUsersDeadline(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	const past, future = "2027-03-01T20:59:59Z", "2027-03-30T20:59:59Z"
	prof := &profile.Profile{Skills: []profile.SkillGroup{{Name: "x", Items: []profile.Skill{{Name: "Excel"}}}}}
	for _, c := range []struct {
		name, posting, own string
		want               int
	}{
		{"posting open", future, "", 1},
		{"posting over", past, "", 0},
		{"no deadline", "", "", 1},
		{"extended, entered by the user", past, future, 1},
		{"over, entered by the user", future, past, 0},
	} {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		ids, _, err := st.UpsertJobs(ctx, "2027-03-05T10:00:00Z", []model.Job{{CanonicalKey: "a|b|c", Source: model.ATSLever, SourceID: "1", URL: "https://x.example/1",
			Title: "Accountant", Company: "Acme", CompanySlug: "acme", DeadlineAt: c.posting, DescriptionText: "We are looking for an accountant with Excel experience who keeps our books, prepares monthly reports and works with the auditors of the company."}})
		if err != nil {
			t.Fatal(err)
		}
		if c.own != "" {
			if err := st.SaveTracking(ctx, ids[0], model.TrackingUpdate{DeadlineAt: c.own}); err != nil {
				t.Fatal(err)
			}
		}
		total, eligible, err := UnscoredEligible(ctx, st, prof, now)
		if err != nil || total != 1 {
			t.Fatalf("%s: total %d, %v", c.name, total, err)
		}
		if len(eligible) != c.want {
			t.Errorf("%s: %d eligible, want %d", c.name, len(eligible), c.want)
		}
		st.Close()
	}
}
