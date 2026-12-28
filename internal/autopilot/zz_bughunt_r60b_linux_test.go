package autopilot

import (
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// The same as TestR60BNoticeNotRecordedIsNotRepeated without a trigger: no file
// of the database can grow or be written any more, as on a full disk.
func TestR60BNoticeOnFullDisk(t *testing.T) {
	e := r60bReady(t, "")
	held := true
	e.run.Quiet = func() bool { return held }
	e.mustRun("tick")
	path := filepath.Join(t.TempDir(), "v.db")
	if _, err := e.st.DB().Exec(`VACUUM INTO ?`, path); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e.run.Store = st
	held = false
	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1, Max: old.Max}); err != nil {
		t.Skip(err)
	}
	var last error
	for range 10 {
		if e.run.HasWork(ctx) {
			_, last = e.run.Run(ctx, "tick")
		}
		e.clock = e.clock.Add(30 * time.Second)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	if len(e.sent) != 1 {
		t.Errorf("the notice was shown %d times in 5 minutes, want 1 (last run: %v)", len(e.sent), last)
	}
}
