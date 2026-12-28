package backup

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Round 70, reviewer B. An import or a reset is only staged; it is applied at the next
// start. The app goes on working until then, for days when it runs in the background,
// but the automatic backup is from the moment of the staging: what the user writes in
// between is deleted at the next start and is in no backup.
func TestR70BWorkAfterStagingIsInABackup(t *testing.T) {
	const mark = "written-by-the-user-r70b"
	for _, c := range []struct {
		name, kind string
		after      bool // the work was done after the staging
		cancel     bool
	}{
		{"import, work after the staging", "restore", true, false},
		{"reset, work after the staging", "reset", true, false},
		{"control: import, work before the staging", "restore", false, false},
		{"control: reset, work before the staging", "reset", false, false},
		{"control: import cancelled", "restore", true, true},
		{"control: reset cancelled", "reset", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, sst := newDataDir(t, "alpha", 1)
			archive := filepath.Join(t.TempDir(), "old.zip")
			if _, err := Export(ctx, sst.DB(), src, "t", archive); err != nil {
				t.Fatal(err)
			}
			dir, st := newDataDir(t, "beta", 2)
			work := func() {
				if err := st.SetSetting(ctx, "r70b", mark); err != nil {
					t.Fatal(err)
				}
			}
			if !c.after {
				work()
			}
			if _, err := PreBackup(ctx, st.DB(), dir, "t", "pre-import"); err != nil {
				t.Fatal(err)
			}
			if c.kind == "reset" {
				if err := StageReset(dir); err != nil {
					t.Fatal(err)
				}
			} else if _, err := StageImport(archive, dir); err != nil {
				t.Fatal(err)
			}
			if c.after {
				work()
			}
			want := c.kind
			if c.cancel {
				want = ""
				if err := CancelPending(dir); err != nil {
					t.Fatal(err)
				}
			}
			st.Close()
			if kind, err := ApplyPending(dir); err != nil || kind != want {
				t.Fatalf("apply: %q %v, want %q", kind, err, want)
			}
			if !r70bFound(t, dir, mark) {
				t.Error("what the user wrote is neither in the live data nor in any backup")
			}
		})
	}
}

// r70bFound looks for text in every file below dir, also inside zip archives.
func r70bFound(t *testing.T, dir, text string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".zip") {
			zr, err := zip.OpenReader(p)
			if err != nil {
				return nil // a file of the fixture that only has the name
			}
			defer zr.Close()
			for _, f := range zr.File {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				b, err := io.ReadAll(rc)
				rc.Close()
				if err != nil {
					return err
				}
				found = found || strings.Contains(string(b), text)
			}
			return nil
		}
		b, err := os.ReadFile(p)
		found = found || strings.Contains(string(b), text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
