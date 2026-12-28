package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// The user keeps profile.yaml and the applications folder in another place
// (Dropbox) and linked them. The backup follows the links (BK-8) and so does a
// save; a restore must write there too, not cut the links.
func TestR54CRestoreKeepsLinks(t *testing.T) {
	ctx := context.Background()
	for _, linked := range []bool{false, true} { // false is the control
		dir, cloud := filepath.Join(t.TempDir(), "Veri Klasörü ğüş"), t.TempDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		home := dir
		if linked {
			home = cloud
			for _, n := range []string{profileName, appsDir} {
				if err := os.Symlink(filepath.Join(cloud, n), filepath.Join(dir, n)); err != nil {
					t.Skip(err)
				}
			}
		}
		letter := filepath.Join(home, appsDir, "acme-1", "on-yazi.txt")
		write := func(p, s string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(filepath.Join(home, profileName), "old\n")
		write(letter, "old")
		st, err := store.Open(filepath.Join(dir, dbName))
		if err != nil {
			t.Fatal(err)
		}
		zip := filepath.Join(t.TempDir(), "yedek.zip")
		m, err := Export(ctx, st.DB(), dir, "1", zip)
		if err != nil || !m.HasProfile || m.Applications != 1 { // control: the backup has both
			t.Fatalf("linked %v: %+v, %v", linked, m, err)
		}
		st.Close()
		write(filepath.Join(home, profileName), "new\n")
		write(letter, "new")
		if _, err := StageImport(zip, dir); err != nil {
			t.Fatal(err)
		}
		if kind, err := ApplyPending(dir); kind != "restore" || err != nil {
			t.Fatalf("linked %v: %q, %v", linked, kind, err)
		}
		for _, p := range []string{profileName, filepath.Join(appsDir, "acme-1", "on-yazi.txt")} {
			if b, _ := os.ReadFile(filepath.Join(dir, p)); string(b) != "old\n" && string(b) != "old" { // control: what the app reads
				t.Fatalf("linked %v: %s in the data folder is %q", linked, p, b)
			}
			if b, _ := os.ReadFile(filepath.Join(home, p)); string(b) != "old\n" && string(b) != "old" {
				t.Errorf("linked %v: %s in the user's own folder is still %q, and the link is gone", linked, p, b)
			}
		}
	}
}
