// file: internal/backup/zz_bughunt_r55a_test.go
package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// The applications folder is a link to Dropbox. The restore removes the folder
// there and then moves the new one in. Stopped between the two, the repeated run
// finds a link to nothing: it must still write to Dropbox and keep the link.
func TestR55ARepeatedRestoreKeepsTheLink(t *testing.T) {
	for _, stopped := range []bool{false, true} { // false is the control
		dir, cloud := t.TempDir(), t.TempDir()
		home := filepath.Join(cloud, appsDir)
		letter := filepath.Join(home, "acme-1", "on-yazi.txt")
		if err := os.MkdirAll(filepath.Dir(letter), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(letter, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		live := filepath.Join(dir, appsDir)
		if err := os.Symlink(home, live); err != nil {
			t.Skip(err)
		}
		st, err := store.Open(filepath.Join(dir, dbName))
		if err != nil {
			t.Fatal(err)
		}
		zip := filepath.Join(t.TempDir(), "yedek.zip")
		if m, err := Export(context.Background(), st.DB(), dir, "1", zip); err != nil || m.Applications != 1 {
			t.Fatalf("control: %+v %v", m, err)
		}
		st.Close()
		if _, err := StageImport(zip, dir); err != nil {
			t.Fatal(err)
		}
		if stopped { // what putBack leaves when it ends after its RemoveAll(target)
			if err := os.Rename(home, home+partSuffix); err != nil {
				t.Fatal(err)
			}
		}
		if kind, err := ApplyPending(dir); kind != "restore" || err != nil {
			t.Fatalf("stopped %v: %q %v", stopped, kind, err)
		}
		if b, _ := os.ReadFile(filepath.Join(live, "acme-1", "on-yazi.txt")); string(b) != "old" { // control
			t.Fatalf("stopped %v: the app reads %q", stopped, b)
		}
		if fi, err := os.Lstat(live); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			_, gone := os.Stat(home)
			t.Errorf("stopped %v: the link is gone; the folder in Dropbox: %v", stopped, gone)
		}
	}
}
