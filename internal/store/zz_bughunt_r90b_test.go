package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The key of an employer lost its legal form: notes, watchlist and views follow it.
func TestBughuntR90BLegalFormMigration(t *testing.T) {
	ctx := context.Background()
	st := openTest(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"Acme A.Ş.", "Beta GmbH", "Gamma"} {
		_, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{r11dJob(model.ATSKariyer, "kariyer", string(rune('1'+i)), name+"|nurse|", name)})
		must(err)
		_, err = st.db.ExecContext(ctx, `UPDATE jobs SET company = ? WHERE company_slug = 'kariyer' AND title = ?`, name, name)
		must(err)
	}
	must(st.SetCompanyNotes(ctx, "acmeas", "long"))
	must(st.SetCompanyNotes(ctx, "acme", "short"))
	must(st.SetCompanyNotes(ctx, "gamma", "stays"))
	_, err := st.db.ExecContext(ctx, `INSERT INTO watched_companies(company_slug, company_name) VALUES ('betagmbh', 'Beta GmbH')`)
	must(err)
	view, err := st.CreateSavedSearch(ctx, "v", model.JobFilter{Companies: []string{"acmeas", "acme", "gamma"}})
	must(err)
	b, err := migrationFS.ReadFile("migrations/1360_legal_forms.sql")
	must(err)
	for range 2 { // a second run changes nothing
		_, err = st.db.ExecContext(ctx, string(b))
		must(err)
	}
	if n, _ := st.CompanyNotes(ctx, "acme"); n != "short\n\nlong" && n != "long\n\nshort" {
		t.Errorf("notes of Acme: %q", n)
	}
	if n, _ := st.CompanyNotes(ctx, "gamma"); n != "stays" {
		t.Errorf("notes of Gamma: %q", n)
	}
	if on, _ := st.IsWatchedCompany(ctx, "beta"); !on {
		t.Error("Beta is no longer watched")
	}
	v, err := st.SavedSearch(ctx, view.ID)
	must(err)
	if l, err := st.ListJobs(ctx, v.Filter, model.Page{Limit: 5}); err != nil || l.Total != 2 || len(v.Filter.Companies) != 2 {
		t.Errorf("view %v: %d jobs, %v", v.Filter.Companies, l.Total, err)
	}
	if EmployerSlug("A.Ş.") == "" || EmployerSlug("Limited") == "" {
		t.Error("a name of legal words only has no key")
	}
}
