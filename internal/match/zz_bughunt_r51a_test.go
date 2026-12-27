// file: internal/match/zz_bughunt_r51a_test.go
package match

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A scored job whose deadline the user corrects to a past day is filtered out at
// the next run, wherever the date was typed.
func TestR51OwnDeadlineOfAScoredJob(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	const past, future = "2027-03-01T23:59:59Z", "2027-03-30T23:59:59Z"
	prof := &profile.Profile{Skills: []profile.SkillGroup{{Name: "x", Items: []profile.Skill{{Name: "Excel"}}}}}
	for _, c := range []struct {
		name string
		set  func(*store.Store, int64) error
		want string
	}{
		{"control: untouched", func(*store.Store, int64) error { return nil }, "ranked"},
		{"control: field editor, past", func(s *store.Store, id int64) error { return s.SetUserField(ctx, id, "deadline", past) }, "filtered_out"},
		{"control: tracking box, future", func(s *store.Store, id int64) error {
			return s.SaveTracking(ctx, id, model.TrackingUpdate{DeadlineAt: future})
		}, "ranked"},
		{"tracking box, past", func(s *store.Store, id int64) error {
			return s.SaveTracking(ctx, id, model.TrackingUpdate{DeadlineAt: past})
		}, "filtered_out"},
	} {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		ids, _, err := st.UpsertJobs(ctx, "2027-03-05T10:00:00Z", []model.Job{{CanonicalKey: "a|b|c", Source: model.ATSLever, SourceID: "1", URL: "https://x.example/1",
			Title: "Accountant", Company: "Acme", CompanySlug: "acme", DeadlineAt: future, DescriptionText: "We are looking for an accountant with Excel experience."}})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := st.MatchRows(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		pv := profile.MatchVersion(prof)
		if err := st.SaveMatch(ctx, ids[0], store.MatchRecord{Status: model.MatchRanked, Score: 80, Profile: pv, At: "2027-03-06T10:00:00Z",
			Hash: hashOf(pv, hashOf(jobPromptText(rows[0].Job)), PromptVersion)}); err != nil {
			t.Fatal(err)
		}
		if err := c.set(st, ids[0]); err != nil {
			t.Fatal(err)
		}
		e := &Engine{Store: st, Profile: func() (*profile.Profile, error) { return prof, nil }, Now: func() time.Time { return now }}
		if _, err := e.Execute(ctx, RunRequest{IDs: ids}); err != nil {
			t.Fatal(err)
		}
		if rows, _ = st.MatchRows(ctx, ids); rows[0].Status != c.want {
			t.Errorf("%s: %q, want %q", c.name, rows[0].Status, c.want)
		}
	}
}
