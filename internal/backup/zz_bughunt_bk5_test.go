package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BK-5: A reset drops only the database. The reset dialog promises "the
// profile stays", and that includes the active variant pointer (profile.active)
// and the named variant files (profiles/*.yaml); only a restore replaces them.
func TestBughuntBK5ResetKeepsVariants(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 2)
	// A user source file too: a reset has never touched sources/, and the
	// BK-6 backup support must not change that.
	if err := os.MkdirAll(filepath.Join(dir, sourcesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sourcesDir, "my-feed.yaml"), []byte("id: my-feed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StageReset(dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	kind, err := ApplyPending(dir)
	if err != nil || kind != "reset" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	if _, err := os.Stat(filepath.Join(dir, dbName)); !os.IsNotExist(err) {
		t.Fatal("database still there after reset")
	}
	kept := map[string]string{
		profileName:                   "name: alpha",
		pointerName:                   "ai",
		profilesDir + "/ai.yaml":      "ai-alpha",
		profilesDir + "/backend.yaml": "backend-alpha",
		appsDir + "/42/cv.txt":        "cv of alpha",
		sourcesDir + "/my-feed.yaml":  "my-feed",
	}
	for name, want := range kept {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s removed by reset: %v", name, err)
			continue
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s = %q, want it to contain %q", name, b, want)
		}
	}
	if kind, _ := ApplyPending(dir); kind != "" {
		t.Fatalf("second apply = %q", kind)
	}
}

// BK-5: a reset staged and then cancelled leaves every file alone.
func TestBughuntBK5CancelledResetKeepsVariants(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 1)
	if err := StageReset(dir); err != nil {
		t.Fatal(err)
	}
	if err := CancelPending(dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if kind, err := ApplyPending(dir); kind != "" || err != nil {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	for _, name := range []string{pointerName, profilesDir + "/ai.yaml", profilesDir + "/backend.yaml", profileName} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s lost after a cancelled reset: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, dbName)); err != nil {
		t.Errorf("database lost after a cancelled reset: %v", err)
	}
}
