package backup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
)

func reopen(t *testing.T, dir string) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func leftovers(t *testing.T, dir string) (out []string) {
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if strings.HasPrefix(e.Name(), exportPrefix) || strings.HasSuffix(e.Name(), partSuffix) {
			out = append(out, e.Name())
		}
	}
	return out
}

// The disk of the target is full: the earlier backup stays and nothing is left behind.
func TestR83BExportToAFullDisk(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full")
	}
	dir, st := newDataDir(t, "alpha", 5)
	out := t.TempDir()
	dest := filepath.Join(out, "b.zip")
	if _, err := Export(ctx, st.DB(), dir, "t", dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/full", dest+partSuffix); err != nil {
		t.Fatal(err)
	}
	if _, err := Export(ctx, st.DB(), dir, "t", dest); err == nil {
		t.Error("no error")
	}
	if _, err := Inspect(dest); err != nil {
		t.Errorf("the earlier backup: %v", err)
	}
	if l := append(leftovers(t, dir), leftovers(t, out)...); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
}

// The app is killed during exports.
func TestR83BExportKilled(t *testing.T) {
	if d := os.Getenv("R83B_DIR"); d != "" {
		st := reopen(t, d)
		for {
			if _, err := Export(ctx, st.DB(), d, "t", os.Getenv("R83B_OUT")); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir, st := newDataDir(t, "alpha", 300)
	st.Close()
	os.MkdirAll(filepath.Join(dir, "applications", "x"), 0o755)
	os.WriteFile(filepath.Join(dir, "applications", "x", "big.pdf"), []byte(strings.Repeat("0123456789abcdef", 200000)), 0o644)
	dest := filepath.Join(t.TempDir(), "b.zip")
	parts := 0
	for i := 0; i < 12; i++ {
		c := exec.Command(os.Args[0], "-test.run", "^TestR83BExportKilled$")
		c.Env = append(os.Environ(), "R83B_DIR="+dir, "R83B_OUT="+dest)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(400+i*23) * time.Millisecond)
		c.Process.Kill()
		c.Wait()
		if _, err := os.Stat(dest + partSuffix); err == nil {
			parts++
		}
		if _, err := os.Stat(dest); err == nil {
			if _, err := Inspect(dest); err != nil {
				t.Fatalf("kill %d: a broken backup under its own name: %v", i, err)
			}
			if _, err := StageImport(dest, t.TempDir()); err != nil {
				t.Fatalf("kill %d: %v", i, err)
			}
		}
		if _, err := ApplyPending(dir); err != nil {
			t.Fatal(err)
		}
		if l := leftovers(t, dir); len(l) > 0 {
			t.Errorf("kill %d: left in the data folder: %v", i, l)
		}
	}
	t.Logf("%d of 12 kills left a .part beside the target", parts)
}

// The app writes while the backup is made, and after a restore was staged.
func TestR83BBackupWhileWriting(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 5)
	db := st.DB()
	if _, err := db.Exec(`CREATE TABLE pair (a INTEGER, b INTEGER); INSERT INTO pair VALUES (0, 0)`); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			tx, err := db.Begin()
			if err != nil {
				t.Error(err)
				return
			}
			tx.Exec(`UPDATE pair SET a = a + 1`)
			tx.Exec(`UPDATE pair SET b = b + 1`)
			if err := tx.Commit(); err != nil {
				t.Error(err)
			}
		}
	}()
	dest := filepath.Join(t.TempDir(), "b.zip")
	for i := 0; i < 10; i++ {
		if _, err := Export(ctx, db, dir, "t", dest); err != nil {
			t.Fatal(err)
		}
		to := t.TempDir()
		if _, err := StageImport(dest, to); err != nil {
			t.Fatal(err)
		}
		if k, err := ApplyPending(to); k != "restore" || err != nil {
			t.Fatal(k, err)
		}
		r := reopen(t, to)
		var a, b int
		if err := r.DB().QueryRow(`SELECT a, b FROM pair`).Scan(&a, &b); err != nil || a != b {
			t.Errorf("%d %d %v", a, b, err)
		}
		r.Close()
	}
	if _, err := StageImport(dest, dir); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	close(stop)
	wg.Wait()
	st.Close()
	if k, err := ApplyPending(dir); k != "restore" || err != nil {
		t.Fatal(k, err)
	}
}
