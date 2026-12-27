package pipeline

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The app is killed (or the computer loses power) after the last failure of a
// reading was written to the queue and before it was written to the job.
func TestBughuntR47KilledBetweenQueueAndJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "vardiya.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T09:00:00Z", []model.Job{{CanonicalKey: "a|b", Source: model.ATSLever, SourceID: "1",
		Title: "Nurse", Company: "Acme", CompanySlug: "acme", URL: "https://x.test/1", DescriptionText: "We are looking for a nurse."}})
	if err != nil {
		t.Fatal(err)
	}
	key := store.QueueKey(store.KindExtract, ids[0])
	if _, err := st.Enqueue(ctx, store.KindExtract, key, `{"jobId":1}`, store.PriorityUserBatch); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkExtractionQueued(ctx, ids[0], key); err != nil {
		t.Fatal(err)
	}
	it, ok, err := st.ClaimNext(ctx, time.Now())
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if final, err := st.FailItem(ctx, it, "invalid answer", time.Time{}); err != nil || !final {
		t.Fatal(final, err)
	}
	st.Close() // killed here: process never reaches SetExtractionStatus

	if st, err = store.Open(path); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := New(st, llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{}))
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if active, _ := st.QueueActive(ctx, key); active {
		return // read again: fine too
	}
	j, err := st.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if j.ExtractionStatus == model.ExtractionQueued {
		t.Errorf("after the restart the job says %q, but nothing waits in the queue", j.ExtractionStatus)
	}
	if again, _ := st.ExtractionTargets(ctx, model.JobFilter{}, false, 10); len(again) != 1 {
		t.Errorf("the job is offered for reading %d times, want 1", len(again))
	}
}
