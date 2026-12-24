package backup

import (
	"os"
	"path/filepath"
	"testing"
)

// The app was closed while a backup ran: the copy of the database and the
// unfinished archive stayed in the data folder for good.
func TestBughuntR36CUnfinishedBackupIsRemoved(t *testing.T) {
	dir := t.TempDir()
	gone := []string{".export-123/vardiya.db", "backups/auto-20261201-100000.zip.part"}
	kept := []string{"vardiya.db", "profile.yaml", "backups/auto-20261130-100000.zip", "backups/notes.part", "applications/a-1/.export-x"}
	for _, n := range append(append([]string{}, gone...), kept...) {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if kind, err := ApplyPending(dir); kind != "" || err != nil {
		t.Fatal(kind, err)
	}
	for _, n := range []string{".export-123", gone[1]} {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Errorf("%s is still there (%v)", n, err)
		}
	}
	for _, n := range kept {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}
