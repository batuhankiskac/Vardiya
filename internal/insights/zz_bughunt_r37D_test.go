package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The company card lost its website once the user switched the source off,
// although its jobs are still in the pool.
func TestBughuntR37DCompanyWebsiteOfDisabledSource(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.AddUserCompany(ctx, model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme", Website: "https://acme.example"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{{CanonicalKey: "k", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Nurse", Company: "Acme", CompanySlug: "acme"}}); err != nil {
		t.Fatal(err)
	}
	for _, off := range []bool{false, true} {
		if err := st.SetCompanyDisabled(ctx, "acme", off); err != nil {
			t.Fatal(err)
		}
		c, err := Company(ctx, st, "acme")
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Jobs) != 1 || c.Website != "https://acme.example" {
			t.Errorf("disabled=%v: %d jobs, website %q", off, len(c.Jobs), c.Website)
		}
	}
}
