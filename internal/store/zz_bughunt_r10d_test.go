package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Rows written while a platform's slug stood for every employer on it.
func TestBughuntR10DEmployerSlugMigration(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{
		{CanonicalKey: "a", Source: model.ATSKariyer, SourceID: "1", URL: "u", Title: "Accountant", Company: "Acme A.Ş.", CompanySlug: "kariyer"},
		{CanonicalKey: "b", Source: model.ATSKariyer, SourceID: "2", URL: "u", Title: "Nurse", Company: "Beta", CompanySlug: "kariyer"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	b, err := migrationFS.ReadFile("migrations/1231_employer_slugs.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`INSERT INTO watched_companies(company_slug, company_name) VALUES ('kariyer', 'Acme A.Ş.'), ('globex', 'Globex')`,
		`INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('kariyer', 'called twice', '')`, string(b)} {
		if _, err := st.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	j, _ := st.GetJob(ctx, ids[0])
	other, _ := st.GetJob(ctx, ids[1])
	if w, _ := st.IsWatchedCompany(ctx, j.EmployerSlug); !w {
		t.Errorf("%q is no longer watched", j.EmployerSlug)
	}
	if w, _ := st.IsWatchedCompany(ctx, "globex"); !w {
		t.Error("globex is no longer watched")
	}
	if n, _ := st.CompanyNotes(ctx, j.EmployerSlug); n != "called twice" {
		t.Errorf("notes = %q", n)
	}
	if n, _ := st.CompanyNotes(ctx, other.EmployerSlug); n != "" {
		t.Errorf("notes of the other employer = %q", n)
	}
}
