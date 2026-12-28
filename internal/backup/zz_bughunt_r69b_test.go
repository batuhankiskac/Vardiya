package backup

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Round 69, reviewer B. A restore replaces the folders sources/ and profiles/ as a
// whole, but the backup made before it holds only the files the app reads: the others
// are deleted and exist nowhere any more.
func TestR69BRestoreKeepsOtherFiles(t *testing.T) {
	for _, c := range []struct {
		name, file string
		archive    bool // the archive has sources and a variant
	}{
		{"source switched off by renaming", "sources/my-feed.yaml.off", true},
		{"notes beside the sources", "sources/notes.txt", true},
		{"variant with a name the app does not read", "profiles/Satis CV.yaml", true},
		{"variant folder, archive without variants", "profiles/Satis CV.yaml", false},
		{"control: a source the app reads (in the backup)", "sources/live.yaml", true},
		{"control: a variant the app reads (in the backup)", "profiles/live.yaml", true},
		{"control: a file in the data folder", "notes.txt", true},
		{"control: sources, archive without sources", "sources/notes.txt", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			const text = "id: written-by-the-user\n"
			write := func(dir, rel string) {
				p := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			src, sst := newDataDir(t, "alpha", 1)
			if c.archive {
				write(src, "sources/old.yaml")
				write(src, "profiles/old.yaml")
			}
			zip := filepath.Join(t.TempDir(), "old.zip")
			if _, err := Export(ctx, sst.DB(), src, "t", zip); err != nil {
				t.Fatal(err)
			}
			dir, st := newDataDir(t, "beta", 2)
			write(dir, c.file)
			pre, err := PreBackup(ctx, st.DB(), dir, "t", "pre-import")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := StageImport(zip, dir); err != nil {
				t.Fatal(err)
			}
			st.Close()
			if kind, err := ApplyPending(dir); err != nil || kind != "restore" {
				t.Fatalf("apply: %q %v", kind, err)
			}
			_, saved := readZip(t, pre)[c.file]
			left := false // anywhere in the data folder, under any name
			filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
				left = left || err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), filepath.Base(c.file))
				return nil
			})
			if !saved && !left {
				t.Errorf("%s was deleted and is in no backup", c.file)
			}
		})
	}
}
