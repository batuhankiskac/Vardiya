package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r6cUpsert(t *testing.T, s *Store, js ...model.Job) []int64 {
	t.Helper()
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", js)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestBughuntR6cSearchCpp(t *testing.T) {
	s := openTest(t)
	a := job("Acme", "C++ Developer", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "1")
	a.DescriptionText = "C++"
	b := job("Market", "Cashier", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "2")
	b.DescriptionText = "customer care"
	r6cUpsert(t, s, a, b)
	for _, q := range []string{"C++", "C#", "++"} {
		r, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range r.Items {
			if it.Title == "Cashier" {
				t.Errorf("search %q returns Cashier (total %d, match %q)", q, r.Total, ftsQuery(q))
			}
		}
	}
}

func TestBughuntR6cPlaceAsciiCity(t *testing.T) {
	s := openTest(t)
	r6cUpsert(t, s, job("Acme", "Dev", "İstanbul", model.EmploymentFullTime, model.RemoteOnsite, "1"),
		job("Beta", "Dev", "İzmir", model.EmploymentFullTime, model.RemoteOnsite, "2"))
	for _, p := range []string{"Istanbul", "istanbul", "izmir"} {
		r, _ := s.ListJobs(ctx, model.JobFilter{Places: []string{p}}, model.Page{})
		if r.Total != 1 {
			t.Errorf("place %q: total %d, want 1", p, r.Total)
		}
	}
}

func TestBughuntR6cMergeHidesNotes(t *testing.T) {
	s := openTest(t)
	ids := r6cUpsert(t, s, job("Acme", "Dev", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "1"),
		job("Acme A.Ş.", "Dev", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "2"))
	if err := s.setStateTx(ctx, ids[1], model.StateSaved, mustTime()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTracking(ctx, ids[1], model.TrackingUpdate{Notes: "called HR", NextAction: "call", NextActionAt: "2026-12-25T10:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	err := s.MergeJobs(ctx, ids[1], ids[0], "2026-12-21T00:00:00Z")
	if err != nil {
		return // refusing is fine
	}
	r, _ := s.ListJobs(ctx, model.JobFilter{States: []model.UserState{model.StateSaved}}, model.Page{})
	tr, _ := s.GetTracking(ctx, ids[0])
	t.Errorf("merge accepted: saved list total=%d, kept job notes=%q state=%q", r.Total, tr.Notes, tr.State)
}

func TestBughuntR6cMergedStillCounted(t *testing.T) {
	s := openTest(t)
	ids := r6cUpsert(t, s, job("Acme", "Dev", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "1"),
		job("Acme", "Developer", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "2"))
	if err := s.MergeJobs(ctx, ids[1], ids[0], "2026-12-21T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	l, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	rows, _ := s.InsightRows(ctx, "")
	f, _ := s.FunnelJobs(ctx)
	if err := s.AddWatchedCompany(ctx, "Acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	w, _ := s.ListWatchedCompanies(ctx)
	if len(rows) != l.Total || len(f) != l.Total || w[0].OpenJobs != l.Total {
		t.Errorf("inbox=%d insights=%d funnel=%d watched=%d", l.Total, len(rows), len(f), w[0].OpenJobs)
	}
}

func mustTime() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) }
