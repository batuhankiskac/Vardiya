package services

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SEC-12: the window renders the description as HTML. A row that did not pass
// the collector (an imported backup) must be cleaned as well.
func TestBughuntR23DescriptionIsCleanedOnRead(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{{CanonicalKey: "a", Source: model.ATSLever, SourceID: "1", URL: "https://x.example", Title: "Dev",
		Company: "Acme", CompanySlug: "acme", DescriptionHTML: `<p>Work <a href="https://x.example">here</a></p>`, DescriptionText: "Work here"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET description_html = description_html || '<img src=x onerror="a()"><script>a()</script>'`); err != nil {
		t.Fatal(err)
	}
	j, err := NewJobService(st).GetJob(ctx, 1)
	if err != nil || strings.Contains(j.DescriptionHTML, "a()") || !strings.Contains(j.DescriptionHTML, `href="https://x.example"`) {
		t.Errorf("%v %q", err, j.DescriptionHTML)
	}
}
