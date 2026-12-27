package backup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r47Profile(name string) *profile.Profile {
	p := profile.New()
	p.Basics.Name = name
	p.Basics.Email = "a@example.com"
	return p
}

// profiles/<slug>.yaml may be a link, as profile.yaml may (BK-8): the app reads
// and lists it, so the backup has to hold it.
func TestBughuntR47LinkedVariant(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights")
	}
	ctx := context.Background()
	src, dst, other := t.TempDir(), t.TempDir(), t.TempDir()
	f := profile.File{Path: filepath.Join(src, profile.FileName)}
	if _, err := f.Save(r47Profile("Ada")); err != nil {
		t.Fatal(err)
	}
	if err := f.CreateVariant("staj"); err != nil {
		t.Fatal(err)
	}
	v := filepath.Join(src, profile.VariantsDirName, "staj.yaml")
	if err := os.Rename(v, filepath.Join(other, "staj.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "staj.yaml"), v); err != nil {
		t.Fatal(err)
	}
	if err := f.SetActive("staj"); err != nil {
		t.Fatal(err)
	}
	if p, err := f.Load(); err != nil || p.Basics.Name != "Ada" {
		t.Fatal("the app reads the linked variant", err)
	}
	st, err := store.Open(filepath.Join(src, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	zip := filepath.Join(other, "b.zip")
	if _, err := Export(ctx, st.DB(), src, "t", zip); err != nil {
		t.Fatal(err)
	}
	if _, err := StageImport(zip, dst); err != nil {
		t.Fatal(err)
	}
	if k, err := ApplyPending(dst); k != "restore" || err != nil {
		t.Fatal(k, err)
	}
	if p, err := (profile.File{Path: filepath.Join(dst, profile.FileName)}).Load(); err != nil || p.Basics.Name != "Ada" {
		t.Errorf("the active profile is gone after the restore: %v", err)
	}
}

// The user saves the backup into the applications folder (the app opens it in
// the file manager, and it may be a link into Documents).
func TestBughuntR47BackupSavedIntoApplications(t *testing.T) {
	dir := t.TempDir()
	apps := filepath.Join(dir, appsDir)
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// About 1 MB that does not get smaller: a small collection of postings.
	if _, err := st.DB().Exec(`INSERT INTO settings(key, value) VALUES ('filler', hex(randomblob(1000000)))`); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(apps, "vardiya-yedek-2026-12-27.zip")
	done := make(chan error, 1)
	go func() {
		_, err := Export(context.Background(), st.DB(), dir, "t", dest)
		done <- err
	}()
	const limit = 200 << 20 // the data is about 2 MB
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			m, err := Inspect(dest)
			if err != nil {
				t.Fatal(err)
			}
			if m.Applications != 0 {
				t.Errorf("the backup holds %d application files, want 0: it packed itself", m.Applications)
			}
			return
		case <-time.After(5 * time.Millisecond):
			if fi, err := os.Stat(dest + ".part"); err == nil && fi.Size() > limit {
				for { // end the copy
					_ = os.Truncate(dest+".part", 0)
					select {
					case <-done:
						t.Fatalf("the backup packs itself without end: %d MB after a few seconds", fi.Size()>>20)
					case <-time.After(time.Millisecond):
					}
				}
			}
		}
	}
}
