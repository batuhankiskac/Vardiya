package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The internship posting is opened again for the next year, with a new deadline.
func TestBughuntR11ARetitleKeepsOldDeadline(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	r10aFetch(t, st, "2026-03-01T10:00:00Z", r10aJob("1", "Summer Intern 2026", "istanbul"))
	if err := st.ApplyExtraction(ctx, 1, Patch{DeadlineAt: "2026-03-31T20:59:59Z"}, "2026-03-01T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	b := r10aJob("1", "Summer Intern 2027", "istanbul")
	b.DeadlineAt = "2027-03-31T20:59:59Z"
	r10aFetch(t, st, "2026-12-20T10:00:00Z", b)
	if j, _ := st.GetJob(ctx, 1); j.DeadlineAt != b.DeadlineAt {
		t.Errorf("%q: board says deadline %s, stored %s", j.Title, b.DeadlineAt, j.DeadlineAt)
	}
}

// Rows from before "+" and "#" were part of the key: same title, same posting.
func TestBughuntR11ALegacyKeyLosesAnalysis(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	a := r10aJob("1", "C++ Developer", "istanbul")
	a.CanonicalKey = "acme|c developer|istanbul"
	r10aFetch(t, st, "2026-12-16T10:00:00Z", a)
	if err := st.ApplyExtraction(ctx, 1, Patch{Summary: "Embedded C++"}, "2026-12-16T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	b := r10aJob("1", "C++ Developer", "istanbul")
	b.CanonicalKey = "acme|c++ developer|istanbul"
	r10aFetch(t, st, "2026-12-17T10:00:00Z", b)
	if j, _ := st.GetJob(ctx, 1); j.Summary == "" || j.ExtractionStatus != model.ExtractionDone {
		t.Errorf("unchanged posting %q lost its analysis: status %q, summary %q", j.Title, j.ExtractionStatus, j.Summary)
	}
}

// The company filter of the inbox lists a whole platform as one employer.
func TestBughuntR11ACompanyFilterOfPlatformJobs(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	mk := func(id, co string) model.Job {
		return model.Job{CanonicalKey: co + "|x|", Source: model.ATSKariyer, SourceID: id, URL: "https://x/" + id, Title: "Uzman", Company: co, CompanySlug: "kariyer"}
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{mk("1", "Acme"), mk("2", "Beta"), mk("3", "Zeta Holding")}); err != nil {
		t.Fatal(err)
	}
	l, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range l.Facets.Companies {
		if f.Count != 1 {
			t.Errorf("filter option %q (%s) stands for %d jobs, it has 1", f.Label, f.Value, f.Count)
		}
	}
}
