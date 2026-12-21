package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The company card lists one job after a merge; its recent changes must not
// name the hidden duplicate.
func TestBughuntR9BCardTransitionsOfMergedJob(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(src model.ATS, title string) model.Job {
		return model.Job{CanonicalKey: "acme|" + title, Source: src, SourceID: title, URL: "https://x.example/" + title, Title: title, Company: "Acme", CompanySlug: "acme"}
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{mk(model.ATSLever, "Go Intern"), mk(model.ATSYouthall, "Go Intern Program")})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[1], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	c, err := Company(ctx, st, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Jobs) != 1 || c.Reached.Saved != 1 || len(c.Transitions) != 1 {
		t.Fatalf("jobs=%d reached.saved=%d transitions=%+v, want 1, 1 and one change", len(c.Jobs), c.Reached.Saved, c.Transitions)
	}
}
