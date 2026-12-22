package backup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBughuntBK1(t *testing.T) {
	srcDir, srcStore := newDataDir(t, "alpha", 3)
	zipPath := filepath.Join(t.TempDir(), "alpha.zip")
	if _, err := Export(ctx, srcStore.DB(), srcDir, "t", zipPath); err != nil {
		t.Fatal(err)
	}
	dir, st := newDataDir(t, "beta", 1)
	if err := StageReset(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	kind, err := ApplyPending(dir)
	if err != nil || kind != "restore" {
		t.Fatalf("after reset then import, apply = %q, %v; want restore", kind, err)
	}
}

func TestBughuntBK2(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 1)
	if err := os.WriteFile(filepath.Join(dir, "applications", "42", "cv 10:05.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out.zip")
	if _, err := Export(ctx, st.DB(), dir, "t", dest); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(dest); err != nil {
		t.Fatalf("app cannot import its own backup: %v", err)
	}
}
