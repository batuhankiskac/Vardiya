package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// "Match again" after a small change of the profile must not take the score from
// an application whose posting has reached its deadline since: the statistics by
// score and the suggested threshold are built from exactly those jobs.
func TestR60BApplicationKeepsItsScoreAfterTheDeadline(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name     string
		deadline int // days from now
		state    model.UserState
		scored   bool
	}{
		{"control: applied, deadline to come", 5, model.StateApplied, true},
		{"control: not applied, deadline passed", -2, model.StateNew, false},
		{"applied, deadline passed", -2, model.StateApplied, true},
		{"interview, deadline passed", -2, model.StateInterview, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			id := e.ids[0]
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
				t.Fatal(err)
			}
			if j := e.job(t, 0); j.MatchStatus != model.MatchRanked {
				t.Fatalf("setup: %q", j.MatchStatus)
			}
			for _, s := range []model.UserState{model.StateApplied, c.state} {
				if c.state == model.StateNew {
					break
				}
				if err := e.st.SetUserState(ctx, id, s); err != nil {
					t.Fatal(err)
				}
			}
			// Time goes by, then the user corrects something in the profile.
			if _, err := e.st.DB().Exec(`UPDATE jobs SET deadline_at = ? WHERE id = ?`, model.FormatTime(now.AddDate(0, 0, c.deadline)), id); err != nil {
				t.Fatal(err)
			}
			p := *e.prof
			p.Skills = append([]profile.SkillGroup(nil), p.Skills[:len(p.Skills)-1]...)
			e.prof = &p
			if err := e.st.SetSetting(ctx, model.SettingProfileVersion, profile.MatchVersion(e.prof)); err != nil {
				t.Fatal(err)
			}
			stale, err := e.st.StaleMatchIDs(ctx, true, 100) // what the banner's "Match again" runs
			if err != nil || len(stale) != 1 {
				t.Fatalf("setup: stale %v %v", stale, err)
			}
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: stale}); err != nil {
				t.Fatal(err)
			}
			rows, err := e.st.FunnelJobs(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.ID == id && (r.MatchScore != nil) != c.scored {
					t.Errorf("status now %q, has a score for the statistics: %v, want %v", e.job(t, 0).MatchStatus, r.MatchScore != nil, c.scored)
				}
			}
		})
	}
}
