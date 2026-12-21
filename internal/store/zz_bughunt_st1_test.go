package store

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// st1BlockWriter lets the first Write through (the BOM, which JobsCSV issues
// before it acquires the connection) and blocks every later Write until
// released, simulating a slow consumer of the CSV export.
type st1BlockWriter struct {
	mu      sync.Mutex
	writes  int
	blocked chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *st1BlockWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.writes++
	n := w.writes
	w.mu.Unlock()
	if n == 1 {
		return len(p), nil
	}
	w.once.Do(func() { close(w.blocked) })
	<-w.release
	return len(p), nil
}

// ST-1: JobsCSV streams rows while holding the pool's single connection
// (SetMaxOpenConns(1)). A writer that blocks mid-export must not starve
// unrelated queries: a concurrent simple query has to complete, otherwise the
// UI and the collectors freeze behind one export.
func TestBughuntST1(t *testing.T) {
	s := openTest(t)
	var jobs []model.Job
	for i := 0; i < 200; i++ {
		jobs = append(jobs, job("acme", fmt.Sprintf("Backend Engineer %03d", i), "İstanbul", model.EmploymentFullTime, model.RemoteHybrid, fmt.Sprint(i)))
	}
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}

	w := &st1BlockWriter{blocked: make(chan struct{}), release: make(chan struct{})}
	exportDone := make(chan error, 1)
	go func() {
		_, err := s.JobsCSV(ctx, w)
		exportDone <- err
	}()

	// The export is now blocked inside a Write while its rows (and therefore
	// the pool's only connection) are still open.
	select {
	case <-w.blocked:
	case <-time.After(15 * time.Second):
		t.Fatal("export never blocked on the writer")
	}

	// While the export holds the only connection, an unrelated read must
	// still be served.
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	start := time.Now()
	_, qerr := s.Stats(qctx)
	elapsed := time.Since(start)

	close(w.release)
	if err := <-exportDone; err != nil {
		t.Fatalf("export after release: %v", err)
	}
	if qerr != nil {
		t.Fatalf("concurrent query starved for %v while a blocked JobsCSV held the single connection: %v", elapsed, qerr)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("concurrent query took %v during the export", elapsed)
	}
}
