package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// Switching off drops the autopilot's waiting readings and gives their calls back; one
// under way and one of the user stay.
func TestSwitchingOffStopsReadings(t *testing.T) {
	e := newEnv(t)
	on := Settings{Enabled: true, MaxExtractPerDay: 10, MaxRerankPerDay: 5, RerankTopK: 5}
	e.enable(on)
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:3]...)
	prio := []int{store.PriorityAutopilot, store.PriorityAutopilot, store.PriorityUserBatch}
	var ids []int64
	for i, j := range standardJobs()[:3] {
		id := e.ids[j.Title]
		ids = append(ids, id)
		key := store.QueueKey(store.KindExtract, id)
		if _, err := e.st.Enqueue(ctx, store.KindExtract, key, `{}`, prio[i]); err != nil {
			t.Fatal(err)
		}
		if err := e.st.MarkExtractionQueued(ctx, id, key); err != nil {
			t.Fatal(err)
		}
		if _, err := e.st.DB().Exec(`INSERT INTO autopilot_jobs(job_id, stage, discovered_at, updated_at) VALUES (?, ?, '2026-12-16T06:30:00Z', '2026-12-16T06:30:00Z')`, id, StageExtracting); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.st.DB().Exec(`UPDATE job_queue SET state = 'running' WHERE key = ?`, store.QueueKey(store.KindExtract, ids[0])); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run.budget().Reserve(ctx, ClassExtract, 2, 10); err != nil {
		t.Fatal(err)
	}
	off := on
	off.Enabled = false
	if _, err := SaveSettings(ctx, e.st, off, e.now()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"queued extracting", " candidate", "queued extracting"} {
		var status, stage string
		if err := e.st.DB().QueryRow(`SELECT j.extraction_status, a.stage FROM jobs j JOIN autopilot_jobs a ON a.job_id = j.id WHERE j.id = ?`, ids[i]).Scan(&status, &stage); err != nil {
			t.Fatal(err)
		}
		if got := status + " " + stage; got != want {
			t.Errorf("job %d is %q, want %q", i, got, want)
		}
	}
	if used, _ := e.run.budget().Used(ctx, ClassExtract, e.now()); used != 1 {
		t.Errorf("%d calls counted, want 1", used)
	}
}
