package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func companyTestJob(t *testing.T, s *Store, company, title string) int64 {
	t.Helper()
	j := job(company, title, "İstanbul", model.EmploymentInternship, model.RemoteOnsite, title)
	if _, err := s.ApplyFetch(ctx, company, "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE title = ?`, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func hasState(states []string, want string) bool {
	for _, s := range states {
		if s == want {
			return true
		}
	}
	return false
}

func TestCompanyReachedStates(t *testing.T) {
	s := openTest(t)
	a := companyTestJob(t, s, "acme", "A")
	b := companyTestJob(t, s, "acme", "B")
	c := companyTestJob(t, s, "acme", "C")
	d := companyTestJob(t, s, "beta", "D")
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
	if err := s.SetUserState(ctx, d, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	got, err := s.CompanyReachedStates(ctx, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("reached rows = %d, want 3: %v", len(got), got)
	}
	for _, want := range []string{"saved", "preparing", "applied", "interview"} {
		if !hasState(got[a], want) {
			t.Errorf("A states %v missing %q", got[a], want)
		}
	}
	for _, want := range []string{"saved", "applied", "rejected"} {
		if !hasState(got[b], want) {
			t.Errorf("B states %v missing %q", got[b], want)
		}
	}
	if len(got[b]) != 3 {
		t.Errorf("B states should be deduplicated: %v", got[b])
	}
	if len(got[c]) != 1 || got[c][0] != "new" {
		t.Errorf("C has no history, only its current state: %v", got[c])
	}
	if _, ok := got[d]; ok {
		t.Errorf("other company job leaked: %v", got)
	}
}

func TestCompanyTransitions(t *testing.T) {
	s := openTest(t)
	a := companyTestJob(t, s, "acme", "A")
	b := companyTestJob(t, s, "acme", "B")
	companyTestJob(t, s, "beta", "D")
	for _, st := range []model.UserState{model.StateSaved, model.StateApplied, model.StateInterview} {
		if err := s.SetUserState(ctx, a, st); err != nil {
			t.Fatal(err)
		}
	}
	for _, st := range []model.UserState{model.StateSaved, model.StateApplied, model.StateRejected} {
		if err := s.SetUserState(ctx, b, st); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.CompanyTransitions(ctx, "acme", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 {
		t.Fatalf("transitions = %d, want 6: %+v", len(all), all)
	}
	last := all[0]
	if last.JobID != b || last.JobTitle != "B" || last.From != "applied" || last.To != "rejected" || last.At == "" {
		t.Errorf("newest transition = %+v", last)
	}
	first := all[len(all)-1]
	if first.JobID != a || first.From != "new" || first.To != "saved" {
		t.Errorf("oldest transition = %+v", first)
	}
	for _, tr := range all {
		if tr.JobID == a || tr.JobID == b {
			continue
		}
		t.Errorf("other company transition leaked: %+v", tr)
	}
	cap2, err := s.CompanyTransitions(ctx, "acme", 2)
	if err != nil || len(cap2) != 2 || cap2[0] != all[0] || cap2[1] != all[1] {
		t.Fatalf("limit=2: %+v err=%v", cap2, err)
	}
}

func TestCompanyNotesWithTime(t *testing.T) {
	s := openTest(t)
	notes, at, err := s.CompanyNotesWithTime(ctx, "acme")
	if err != nil || notes != "" || at != "" {
		t.Fatalf("empty notes: %q %q %v", notes, at, err)
	}
	if err := s.SetCompanyNotes(ctx, "acme", "Kültür notu"); err != nil {
		t.Fatal(err)
	}
	notes, at, err = s.CompanyNotesWithTime(ctx, "acme")
	if err != nil || notes != "Kültür notu" || at == "" {
		t.Fatalf("saved notes: %q %q %v", notes, at, err)
	}
	if n, err := s.CompanyNotes(ctx, "acme"); err != nil || n != notes {
		t.Fatalf("CompanyNotes = %q %v", n, err)
	}
	if err := s.SetCompanyNotes(ctx, "acme", ""); err != nil {
		t.Fatal(err)
	}
	notes, at, err = s.CompanyNotesWithTime(ctx, "acme")
	if err != nil || notes != "" || at != "" {
		t.Fatalf("deleted notes: %q %q %v", notes, at, err)
	}
}
