package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRetry(t *testing.T) {
	busy, lasting := errors.New("busy"), errors.New("lasting")
	oldT, oldP := transient, patience
	defer func() { transient, patience = oldT, oldP }()
	transient = func(err error) bool { return err == busy }
	patience = 60 * time.Millisecond
	n := 0
	if err := retry(func() error {
		if n++; n < 4 {
			return busy
		}
		return nil
	}); err != nil || n != 4 {
		t.Errorf("busy for a moment: %v after %d", err, n)
	}
	n = 0
	if err := retry(func() error { n++; return lasting }); err != lasting || n != 1 {
		t.Errorf("lasting error: %v after %d", err, n)
	}
	if err := retry(func() error { return busy }); err != busy {
		t.Errorf("busy for good: %v", err)
	}
}

// Another part of the app reads a file while it is replaced or removed.
func TestBughuntR19ReplaceWhileOpen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "profile.yaml")
	for name, f := range map[string]func() error{
		"rename": func() error { return Rename(p+".tmp", p) },
		"remove": func() error { return Remove(p) },
	} {
		if err := errors.Join(os.WriteFile(p, []byte("old"), 0o600), os.WriteFile(p+".tmp", []byte("new"), 0o600)); err != nil {
			t.Fatal(err)
		}
		r, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(150*time.Millisecond, func() { r.Close() })
		if err := f(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBughuntR19ReadersAndWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if b, err := ReadFile(p); err != nil || string(b) != "x" {
					t.Errorf("read: %q %v", b, err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
	for range 300 {
		if err := errors.Join(WriteFile(p+".tmp", []byte("x"), 0o600), Rename(p+".tmp", p)); err != nil {
			t.Errorf("write: %v", err)
			break
		}
	}
	close(stop)
	wg.Wait()
}
