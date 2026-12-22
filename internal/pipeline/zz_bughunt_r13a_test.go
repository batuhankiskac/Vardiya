package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// The kept job is opened, but the analysis is queued for the hidden copy.
func TestBughuntR13AAddAgainAnalysesHiddenCopy(t *testing.T) {
	ctx := context.Background()
	p, st := setup(t, &fakeLLM{})
	f := webfetch.New(r12bPage(`<h1>Cook</h1><main><p>` + strings.Repeat("Our kitchen is looking for a cook. ", 5) + `</p></main>`))
	const link = "https://jobs.example.com/cook"
	first, err := p.AddByURL(ctx, f, link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DELETE FROM job_queue`); err != nil {
		t.Fatal(err)
	}
	_ = st.SetExtractionStatus(ctx, first.JobID, "", "")
	kept := addJob(t, st, "1", "Cook (m/f)")
	if err := st.MergeJobs(ctx, first.JobID, kept, "2026-12-10T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	again, err := p.AddByURL(ctx, f, link)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := st.GetJob(ctx, kept)
	h, _ := st.GetJob(ctx, first.JobID)
	if again.Queued && k.ExtractionStatus == "" {
		t.Errorf("queued=%v; shown job %d status %q, hidden copy %d status %q", again.Queued, kept, k.ExtractionStatus, first.JobID, h.ExtractionStatus)
	}
}
