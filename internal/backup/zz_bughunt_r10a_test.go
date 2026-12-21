package backup

import (
	"os"
	"path/filepath"
	"testing"
)

// The live database is locked at the first launch after an import (a second
// instance, a virus scanner, a sync client). Nothing was restored, so the
// user's own profile and packages must still be there, also after Cancel.
func TestBughuntR10ALockedDatabaseHalfRestores(t *testing.T) {
	zipPath := r9bZip(t)
	dir, st := newDataDir(t, "beta", 1)
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// Stand-in for the lock that also works as root: a non-empty directory
	// cannot be removed by os.Remove.
	live := filepath.Join(dir, "vardiya.db")
	if err := os.Rename(live, live+".keep"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(live, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if kind, err := ApplyPending(dir); err == nil {
		t.Fatalf("setup: must fail, got %q", kind)
	}
	if err := os.RemoveAll(live); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(live+".keep", live); err != nil {
		t.Fatal(err)
	}
	if !HasPending(dir) {
		t.Fatal("setup: still staged")
	}
	if err := CancelPending(dir); err != nil {
		t.Fatal(err)
	}
	p, _ := os.ReadFile(filepath.Join(dir, "profile.yaml"))
	cv, _ := os.ReadFile(filepath.Join(dir, "applications", "42", "cv.txt"))
	if string(p) != "basics:\n  name: beta\n" || string(cv) != "cv of beta" {
		t.Fatalf("restore failed and was cancelled, but beta's database now sits next to profile=%q cv=%q", p, cv)
	}
}
