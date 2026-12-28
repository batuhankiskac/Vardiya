//go:build unix && !solaris && !illumos && !aix

package instance

import (
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestClaim(t *testing.T) {
	defer func(d time.Duration) { patience = d }(patience)
	patience = 3 * time.Second
	free := func() { // the first copy ends
		for _, f := range held {
			f.Close()
		}
		held = nil
	}
	defer free()

	dir := t.TempDir()
	var shown atomic.Int32
	var ready atomic.Bool
	show := func() bool {
		if ready.Load() {
			shown.Add(1)
		}
		return ready.Load()
	}
	if !Claim(dir, show) {
		t.Fatal("the first start is turned away")
	}
	// Started twice in a row: the first has no window yet.
	time.AfterFunc(time.Second, func() { ready.Store(true) })
	if Claim(dir, show) || shown.Load() != 1 {
		t.Fatalf("second start: the window was shown %d times, want 1", shown.Load())
	}
	if !Claim(t.TempDir(), show) {
		t.Fatal("another folder is taken as well")
	}
	// Closed and opened again at once: the first is still ending.
	ready.Store(false)
	time.AfterFunc(time.Second, free)
	if !Claim(dir, show) {
		t.Fatal("the start after closing is turned away")
	}
	free()

	// Killed: the files are still there, the lock is not.
	crashed := t.TempDir()
	l, err := net.Listen("unix", filepath.Join(crashed, socketName))
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	if err := os.WriteFile(filepath.Join(crashed, lockName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ready.Store(true)
	if !Claim(crashed, show) {
		t.Fatal("a crash keeps the app from starting")
	}
	time.Sleep(100 * time.Millisecond)
	if Claim(crashed, show) {
		t.Fatal("the folder is not held after a crash")
	}
}
