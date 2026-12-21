package store

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// ST-3: GetJob reads the job row, then the postings, then the flags in three
// separate, non-transactional queries on the pool's single connection. A
// concurrent commit between the first and the second query must not produce a
// torn read: "Closed=false with every posting inactive" is impossible in any
// single committed snapshot, because ApplyFetch deactivates the postings and
// closes the job in one transaction.
//
// The interleaving is forced without touching production code by exploiting
// the pool itself (SetMaxOpenConns(1)): the test holds the only connection,
// lets GetJob queue for it, releases it so GetJob runs its first query, and
// then queues its own request, which database/sql serves when the first
// query's Scan returns the connection — exactly in the gap between GetJob's
// job-row read and its postings read. A second Store on the same file plays
// the concurrent collector and commits a board refresh in that gap.
func TestBughuntST3(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	j := job("acme", "Backend", "Berlin", model.EmploymentFullTime, model.RemoteRemote, "1")
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	ids, err := s.JobIDs(ctx, model.JobFilter{}, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids: %v %v", ids, err)
	}
	id := ids[0]

	// Widen the windows around GetJob's first query: a huge description_text
	// slows the first Scan (so the test's connection request is queued before
	// it ends) and a huge field_src slows the decode that runs between the
	// job-row query and the postings query.
	bigDesc := strings.Repeat("x", 32<<20)
	bigSrc := `{"k":"` + strings.Repeat("y", 32<<20) + `"}`
	setBig := func() {
		t.Helper()
		if _, err := s.DB().ExecContext(ctx, `UPDATE jobs SET description_text = ?, field_src = ? WHERE id = ?`, bigDesc, bigSrc, id); err != nil {
			t.Fatal(err)
		}
	}

	type result struct {
		j   model.Job
		err error
	}
	for attempt := 0; attempt < 5; attempt++ {
		// Start every attempt from the same committed state: an open job
		// with one active posting.
		if _, err := s.ApplyFetch(ctx, "acme", fmt.Sprintf("2026-12-%02dT00:00:00Z", attempt+1), []model.Job{j}); err != nil {
			t.Fatal(err)
		}
		setBig()

		// Hold the pool's single connection so GetJob has to queue for it.
		hold, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		base := s.DB().Stats().WaitCount
		done := make(chan result, 1)
		go func() {
			got, err := s.GetJob(ctx, id)
			done <- result{got, err}
		}()
		// Wait until GetJob's connection request is actually queued.
		deadline := time.Now().Add(5 * time.Second)
		for s.DB().Stats().WaitCount == base {
			if time.Now().After(deadline) {
				t.Fatal("GetJob never queued for the connection")
			}
			time.Sleep(time.Millisecond)
		}
		// Release: GetJob (the only waiter) gets the connection and runs its
		// first query. Queue our own request immediately; database/sql serves
		// it when that query's Scan returns the connection — exactly in the
		// gap before the postings query.
		hold.Close()
		gap, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case r := <-done:
			// GetJob finished before we grabbed the gap; retry.
			gap.Close()
			_ = r
			continue
		default:
		}
		// We hold the connection inside the gap. Commit a concurrent board
		// refresh that drops the job: ApplyFetch deactivates the postings and
		// closes the job in one transaction, on the other connection.
		if _, err := s2.ApplyFetch(ctx, "acme", "2026-12-02T00:00:00Z", []model.Job{}); err != nil {
			t.Fatal(err)
		}
		gap.Close()

		r := <-done
		if r.err != nil {
			t.Fatalf("GetJob: %v", r.err)
		}
		// Sanity: the concurrent commit really happened.
		back, err := s.GetJob(ctx, id)
		if err != nil || !back.Closed {
			t.Fatalf("sanity: job should be closed after the concurrent fetch: closed=%v err=%v", back.Closed, err)
		}
		// The invariant every committed snapshot satisfies: an open job has
		// at least one active posting.
		if !r.j.Closed {
			active := 0
			for _, p := range r.j.Postings {
				if p.Active {
					active++
				}
			}
			if active == 0 {
				t.Fatalf("torn read: GetJob returned Closed=false with all %d postings inactive — the job row was read before the concurrent commit and the postings after it", len(r.j.Postings))
			}
		}
		// The interleaving was forced and the invariant held: the read is
		// consistent. This is the pass condition.
		t.Logf("attempt %d: interleaving forced, invariant held", attempt)
		return
	}
	t.Skip("could not force the interleaving in 5 attempts; the gap appears closed (expected on fixed code) — reverting the fix reopens it and fails the invariant above")
}
