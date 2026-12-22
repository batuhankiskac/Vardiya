package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r13Migrate(t *testing.T, st *Store) {
	t.Helper()
	b, err := migrationFS.ReadFile("migrations/1233_salary_again.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(string(b)); err != nil {
		t.Fatal(err)
	}
}

// A saved view made before round 11 holds the slug of a board; for a company
// the user added that is "u-<board>", which is never the key of its name.
func TestBughuntR13AOldViewOfOwnBoard(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSGreenhouse, "u-acme", "1", "u acme|a|", "A")
	a.Company = "Acme"
	b := r11dJob(model.ATSGreenhouse, "rollic", "2", "rollic|b|", "B")
	b.Company = "Rollic Games"
	st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a, b})
	for _, slug := range []string{"u-acme", "rollic"} {
		r, err := st.ListJobs(ctx, model.JobFilter{Companies: []string{slug}}, model.Page{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != 1 {
			t.Errorf("view of company %q shows %d jobs, want 1", slug, r.Total)
		}
	}
}

// The pay read from the old text stays after a retitle whose text has none.
func TestBughuntR13ARetitleKeepsOldPay(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|intern|izmir", "Intern")
	a.DescriptionText = "Pay: 30.000 TL"
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-10T00:00:00Z", []model.Job{a}); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyExtraction(ctx, 1, Patch{SalaryText: "30.000 TL"}, "2026-12-10T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	b := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|senior engineer|izmir", "Senior Engineer")
	b.DescriptionText = "Another job, no pay stated"
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-11T00:00:00Z", []model.Job{b}); err != nil {
		t.Fatal(err)
	}
	_ = st.ApplyExtraction(ctx, 1, Patch{Summary: "x"}, "2026-12-11T01:00:00Z")
	if j, _ := st.GetJob(ctx, 1); j.SalaryText != "" {
		t.Errorf("%q shows pay %q (%v)", j.Title, j.SalaryText, *j.SalaryMin)
	}
}

// Two openings, one hidden, one applied to; the employer gives both one title.
func TestBughuntR13ARetitleTakesHiddenOverApplied(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|cook day|izmir", "Cook Day")
	b := r11dJob(model.ATSGreenhouse, "acme", "2", "acme|cook night|izmir", "Cook Night")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-10T00:00:00Z", []model.Job{a, b}); err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserState(ctx, 1, model.StateHidden)
	_ = st.SetUserState(ctx, 2, model.StateApplied)
	c := r11dJob(model.ATSGreenhouse, "acme", "1", "acme|cook|izmir", "Cook")
	c.Postings = []model.Posting{{Source: c.Source, SourceID: "1", URL: c.URL}, {Source: c.Source, SourceID: "2", URL: "https://acme/2"}}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-11T00:00:00Z", []model.Job{c}); err != nil {
		t.Fatal(err)
	}
	h, _ := st.GetJob(ctx, 1)
	p, _ := st.GetJob(ctx, 2)
	if p.Closed || p.Title != "Cook" {
		t.Errorf("applied job: %q closed=%v; hidden job: %q closed=%v", p.Title, p.Closed, h.Title, h.Closed)
	}
}

// Before round 12 a job page without an amount was stored as "TRY - MONTH".
// Reading the page again gives "", which leaves the old text in place for good.
func TestBughuntR13AOldEmptyPayText(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r11dJob(model.ATSYouthall, "acme", "1", "acme|cook|izmir", "Cook")
	a.SalaryText = "TRY - MONTH"
	st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{a})
	r13Migrate(t, st)
	a.SalaryText = ""
	st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{a})
	if err := st.ApplyExtraction(ctx, 1, Patch{SalaryText: "30.000 TL"}, "2026-12-11T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, 1); j.SalaryText != "30.000 TL" {
		t.Errorf("pay text %q, amount %v", j.SalaryText, j.SalaryMin)
	}
}

// Amounts parsed by an older version are never parsed again.
func TestBughuntR13AOldAmountsStay(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{r11dJob(model.ATSManual, "manual-acme", "1", "acme|cook|izmir", "Cook")})
	if err := st.ApplyExtraction(ctx, 1, Patch{SalaryText: "52 500 EUR per year"}, "2026-12-10T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// what the parser of round 11 stored for this text
	if _, err := st.db.Exec(`UPDATE jobs SET salary_min = 52, salary_max = 500`); err != nil {
		t.Fatal(err)
	}
	r13Migrate(t, st)
	if _, err := st.BackfillSalary(ctx); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, 1); *j.SalaryMin != 52500 {
		t.Errorf("%q shown as %v to %v", j.SalaryText, *j.SalaryMin, *j.SalaryMax)
	}
}
