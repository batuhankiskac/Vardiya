package store

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// ST-4: SaveApplication commits the upsert and then reads the row back in a
// separate connection acquisition, not in one transaction. A concurrent
// DeleteApplication that commits in between must not make SaveApplication
// report failure for a save that actually committed (or return another
// writer's row).
//
// The interleaving is forced without touching production code by exploiting
// the pool itself (SetMaxOpenConns(1)): the test holds the only connection,
// lets the upsert queue for it, releases it, and queues its own request,
// which database/sql serves when the upsert returns the connection — exactly
// in the gap before the read-back. The delete issued there is the same DELETE
// DeleteApplication runs; with a single connection a concurrent deleter would
// acquire the connection in precisely this gap.
func TestBughuntST4(t *testing.T) {
	s := openTest(t)
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{
		job("acme", "Backend", "Berlin", model.EmploymentFullTime, model.RemoteRemote, "1"),
	}); err != nil {
		t.Fatal(err)
	}
	ids, err := s.JobIDs(ctx, model.JobFilter{}, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids: %v %v", ids, err)
	}
	id := ids[0]

	// A large letter slows the upsert just enough for the test to queue its
	// own connection request while the upsert holds the single connection.
	row := model.ApplicationRow{JobID: id, Lang: "tr", Letter: `{"text":"` + strings.Repeat("x", 16<<20) + `"}`}

	type result struct {
		r   model.ApplicationRow
		err error
	}
	for attempt := 0; attempt < 5; attempt++ {
		hold, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		base := s.DB().Stats().WaitCount
		done := make(chan result, 1)
		go func() {
			r, err := s.SaveApplication(ctx, row)
			done <- result{r, err}
		}()
		// Wait until the upsert's connection request is actually queued.
		deadline := time.Now().Add(5 * time.Second)
		for s.DB().Stats().WaitCount == base {
			if time.Now().After(deadline) {
				t.Fatal("SaveApplication never queued for the connection")
			}
			time.Sleep(time.Millisecond)
		}
		// Release: the upsert (the only waiter) gets the connection and runs.
		// Queue our own request immediately; it is served when the upsert
		// returns the connection — exactly in the gap before the read-back.
		hold.Close()
		gap, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case r := <-done:
			// SaveApplication finished before we grabbed the gap; retry.
			gap.Close()
			_ = r
			continue
		default:
		}
		// We hold the connection inside the gap; SaveApplication is blocked
		// on its read-back. Commit a concurrent DeleteApplication here.
		if _, err := gap.ExecContext(ctx, `DELETE FROM applications WHERE job_id = ?`, id); err != nil {
			t.Fatal(err)
		}
		gap.Close()

		res := <-done
		// Sanity: the save committed and the concurrent delete committed.
		if _, err := s.GetApplication(ctx, id); err != ErrNotFound {
			t.Fatalf("sanity: application should be deleted after the concurrent delete: %v", err)
		}
		if res.err != nil {
			t.Fatalf("SaveApplication reported failure (%v) for a save that committed: the read-back raced a concurrent DeleteApplication", res.err)
		}
		if res.r.ID == 0 || res.r.JobID != id {
			t.Fatalf("SaveApplication returned another writer's row: %+v", res.r)
		}
		// The interleaving was forced and the save stayed consistent. This
		// is the pass condition.
		t.Logf("attempt %d: interleaving forced, save consistent", attempt)
		return
	}
	t.Skip("could not force the interleaving in 5 attempts; the gap appears closed (expected on fixed code) — reverting the fix reopens it and fails the checks above")
}
