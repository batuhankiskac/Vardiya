package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR12ARetitleDeadline(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSKariyer, "kariyer", "1", "acme|cook|izmir", "Cook")
	a.DeadlineAt, a.DescriptionText = "2027-01-15T20:59:59Z", "text"
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserState(ctx, ids[0], model.StateApplied)
	b := r11dJob(model.ATSKariyer, "kariyer", "1", "acme|head cook|izmir", "Head Cook")
	if _, _, err := st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[0]); j.DeadlineAt != a.DeadlineAt {
		t.Errorf("title %q, deadline %q, want %q", j.Title, j.DeadlineAt, a.DeadlineAt)
	}
}

func r12aMigrate(t *testing.T, st *Store, qs ...string) {
	t.Helper()
	b, _ := migrationFS.ReadFile("migrations/1232_employer_names.sql")
	for _, q := range append(qs, string(b)) {
		if _, err := st.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// notes under the dashed key that 1231 (as run by the previous build) wrote
func TestBughuntR12ADashedNotes(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	j := r11dJob(model.ATSKariyer, "kariyer", "1", "dream games|a|", "A")
	j.Company = "Dream Games"
	ids, _, _ := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{j})
	r12aMigrate(t, st, `INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('dream-games', 'called', '2026-12-20T00:00:00Z')`)
	got, _ := st.GetJob(ctx, ids[0])
	if n, _ := st.CompanyNotes(ctx, got.EmployerSlug); n != "called" {
		t.Errorf("notes of %q: %q", got.EmployerSlug, n)
	}
}

// The user wrote notes on both the link job and the board job of one employer.
func TestBughuntR12ANotesCollision(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a, b := r11dJob(model.ATSManual, "manual-acme", "1", "acme|a|", "A"), r11dJob(model.ATSGreenhouse, "acme", "2", "acme|b|", "B")
	ids, _, _ := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a, b})
	r12aMigrate(t, st, `INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('acme', 'old', '2026-01-01T00:00:00Z')`,
		`INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('manual-acme', 'interview on Monday', '2026-12-20T00:00:00Z')`)
	got, _ := st.GetJob(ctx, ids[0])
	if n, _ := st.CompanyNotes(ctx, got.EmployerSlug); n == "old" {
		t.Errorf("notes of the link job %q replaced by %q", got.EmployerSlug, n)
	}
}

// Notes of company slug "acme" (Acme Robotics) and another employer called Acme.
func TestBughuntR12ANotesOtherEmployer(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a, b := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|a|", "A"), r11dJob(model.ATSManual, "manual-acme", "2", "acme x|b|", "B")
	a.Company = "Acme Robotics"
	ids, _, _ := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a, b})
	r12aMigrate(t, st, `INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('acme', 'robotics notes', '2026-01-01T00:00:00Z')`,
		`INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('manual-acme', 'mine', '2026-12-20T00:00:00Z')`)
	got, _ := st.GetJob(ctx, ids[1])
	if n, _ := st.CompanyNotes(ctx, got.EmployerSlug); n != "mine" {
		t.Errorf("notes of %q: %q", got.Company, n)
	}
}

// Filter by the facet value of an employer whose key equals another board's slug.
func TestBughuntR12AFilterOther(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a, b := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|a|", "A"), r11dJob(model.ATSManual, "manual-acme", "2", "acme x|b|", "B")
	a.Company = "Acme Robotics"
	st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a, b})
	r, err := st.ListJobs(ctx, model.JobFilter{Companies: []string{"acme"}}, model.Page{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Facets.Companies {
		t.Logf("%+v", f)
	}
	if r.Total != 1 {
		t.Errorf("total %d, want 1", r.Total)
	}
}
