package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

func r9bZip(t *testing.T) string {
	t.Helper()
	srcDir, src := newDataDir(t, "alpha", 3)
	zipPath := filepath.Join(t.TempDir(), "alpha.zip")
	if _, err := Export(ctx, src.DB(), srcDir, "t", zipPath); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

// A file of the live data is locked at the first launch after an import (an
// open CV on Windows, for example). The next launch must finish the restore.
func TestBughuntR9BFailedRestoreIsFinishedLater(t *testing.T) {
	zipPath := r9bZip(t)
	dir, st := newDataDir(t, "beta", 1)
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// Stand-in for the lock that also works as root: a non-empty directory in
	// the place of profile.yaml cannot be replaced by a rename.
	live := filepath.Join(dir, "profile.yaml")
	if err := os.Remove(live); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(live, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPending(dir); err == nil {
		t.Fatal("setup: the first launch must fail")
	}
	if err := os.RemoveAll(live); err != nil {
		t.Fatal(err)
	}
	kind, err := ApplyPending(dir)
	b, _ := os.ReadFile(live)
	cv, _ := os.ReadFile(filepath.Join(dir, "applications", "42", "cv.txt"))
	if kind != "restore" || err != nil || string(b) != "basics:\n  name: alpha\n" || string(cv) != "cv of alpha" {
		t.Fatalf("second launch: kind=%q err=%v profile=%q cv=%q; the database is alpha's, the rest was never restored", kind, err, b, cv)
	}
}

// The app is killed (or the machine loses power) while an import is being
// unpacked. The half-written copy must not replace the live database.
func TestBughuntR9BInterruptedImportKeepsLiveData(t *testing.T) {
	zipPath := r9bZip(t)
	dir, st := newDataDir(t, "beta", 1)
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// What the disk holds when the process dies during the copy of the first
	// archive entry (vardiya.db).
	pending := filepath.Join(dir, "pending")
	b, err := os.ReadFile(filepath.Join(pending, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(pending); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pending, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "vardiya.db"), b[:len(b)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	kind, aerr := ApplyPending(dir)
	st2, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatalf("ApplyPending = %q, %v; the live database was replaced and the app no longer starts: %v", kind, aerr, err)
	}
	defer st2.Close()
	var title string
	if err := st2.DB().QueryRow(`SELECT title FROM jobs`).Scan(&title); err != nil || title != "beta job" {
		t.Fatalf("ApplyPending = %q, %v; live data lost: title=%q err=%v", kind, aerr, title, err)
	}
}
