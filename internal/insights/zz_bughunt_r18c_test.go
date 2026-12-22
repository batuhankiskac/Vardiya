package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR18CCompanyWebsiteWhenBoardSlugDiffers(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.AddUserCompany(ctx, model.Company{Slug: "acme-board", Name: "Acme Robotics", ATS: model.ATSLever, Board: "acme", Website: "https://acme.example"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{{CanonicalKey: "k", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Intern", Company: "Acme Robotics", CompanySlug: "acme-board"}}); err != nil {
		t.Fatal(err)
	}
	ids, _ := st.JobIDs(ctx, model.JobFilter{}, 1)
	j, err := st.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	c, err := Company(ctx, st, j.EmployerSlug)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Jobs) != 1 {
		t.Fatalf("setup: slug %q jobs %d", j.EmployerSlug, len(c.Jobs))
	}
	if c.Website != "https://acme.example" {
		t.Errorf("website %q for employer slug %q", c.Website, j.EmployerSlug)
	}
}
