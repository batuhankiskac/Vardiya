package backup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestR43VariantMadeAfterFailedRestore(t *testing.T) {
	dir, st := newDataDir(t, "beta", 1)
	st.Close()
	if _, err := StageImport(r9bZip(t), dir); err != nil {
		t.Fatal(err)
	}
	// State after a launch that cleared the old variants and then could not
	// move pending/profiles; the app opened and the user made a variant.
	_ = os.Remove(filepath.Join(dir, "profile.active"))
	_ = os.RemoveAll(filepath.Join(dir, "profiles"))
	_ = os.WriteFile(filepath.Join(dir, "pending", clearedMark), nil, 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "profiles"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "profiles", "new.yaml"), []byte("basics:\n  name: n\n"), 0o644)
	if k, err := ApplyPending(dir); k != "restore" || err != nil {
		t.Errorf("next launch: %q %v", k, err)
	}
}
