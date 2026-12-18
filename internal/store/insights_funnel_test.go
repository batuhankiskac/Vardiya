package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func funnelJob(t *testing.T, s *Store, title, source, role string) int64 {
	t.Helper()
	j := job("acme", title, "İstanbul", model.EmploymentInternship, model.RemoteOnsite, title)
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE title = ?`, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET source = ?, role_category = ? WHERE id = ?`, source, role, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFunnelJobs(t *testing.T) {
	s := openTest(t)
	a := funnelJob(t, s, "A", "lever", "software")
	b := funnelJob(t, s, "B", "greenhouse", "data")
	c := funnelJob(t, s, "C", "lever", "software")
	d := funnelJob(t, s, "D", "lever", "software") // no state history at all
	e := funnelJob(t, s, "E", "lever", "software")

	for _, st := range []model.UserState{model.StateSaved, model.StatePreparing, model.StateApplied, model.StateInterview} {
		if err := s.SetUserState(ctx, a, st); err != nil {
			t.Fatal(err)
		}
	}
	for _, st := range []model.UserState{model.StateSaved, model.StateApplied, model.StateRejected} {
		if err := s.SetUserState(ctx, b, st); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetUserState(ctx, c, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserState(ctx, e, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = ? WHERE id = ?`, 82.5, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = ? WHERE id = ?`, 55.0, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_score = ? WHERE id = ?`, 70.0, d); err != nil {
		t.Fatal(err)
	}
	// Filtered-out/prefiltered rows store match_score = 0 as a placeholder;
	// only ranked rows carry a real fit score.
	if _, err := s.DB().Exec(`UPDATE jobs SET match_status = 'filtered_out', match_score = 0 WHERE id = ?`, e); err != nil {
		t.Fatal(err)
	}

	rows, err := s.FunnelJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	byID := map[int64]FunnelJob{}
	for _, r := range rows {
		byID[r.ID] = r
	}

	ra := byID[a]
	if ra.Source != "lever" || ra.RoleCategory != "software" || ra.UserState != "interview" {
		t.Errorf("A metadata = %+v", ra)
	}
	if ra.MatchScore == nil || *ra.MatchScore != 82.5 {
		t.Errorf("A score = %v", ra.MatchScore)
	}
	for _, want := range []string{"saved", "preparing", "applied", "interview"} {
		if !containsString(ra.HistoryStates, want) {
			t.Errorf("A history %v missing %q", ra.HistoryStates, want)
		}
	}

	rb := byID[b]
	if rb.Source != "greenhouse" || rb.RoleCategory != "data" || rb.UserState != "rejected" {
		t.Errorf("B metadata = %+v", rb)
	}
	if rb.MatchScore == nil || *rb.MatchScore != 55 {
		t.Errorf("B score = %v", rb.MatchScore)
	}
	if len(rb.HistoryStates) != 3 {
		t.Errorf("B history = %v", rb.HistoryStates)
	}

	rc := byID[c]
	if rc.UserState != "saved" || len(rc.HistoryStates) != 1 || rc.HistoryStates[0] != "saved" {
		t.Errorf("C = %+v", rc)
	}
	if rc.MatchScore != nil {
		t.Errorf("C score must be nil, got %v", *rc.MatchScore)
	}

	rd := byID[d]
	if rd.UserState != "new" || len(rd.HistoryStates) != 0 {
		t.Errorf("D = %+v", rd)
	}
	if rd.MatchScore == nil || *rd.MatchScore != 70 {
		t.Errorf("D score = %v", rd.MatchScore)
	}

	re := byID[e]
	if re.UserState != "applied" || re.MatchScore != nil {
		t.Errorf("filtered_out row must have nil score: %+v", re)
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
