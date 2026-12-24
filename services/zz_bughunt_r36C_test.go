package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// profile.yaml edited in another program while the app runs: the profile screen
// showed the new file, the scores of the old one still counted as current.
func TestBughuntR36CProfileEditedOutside(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	write := func(role string) {
		if err := os.WriteFile(path, []byte("schema_version: 1\nbasics:\n  name: Deniz Örnek\npreferences:\n  target_roles: ["+role+"]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Garson")
	s := NewProfileService(profile.File{Path: path}, st, nil)
	first, err := s.Get(ctx)
	if err != nil || first.LoadError != "" {
		t.Fatal(first.LoadError, err)
	}
	version := func() string {
		v, _ := st.GetSetting(ctx, store.SettingProfileVersion)
		return v
	}
	write("Hemşire")
	second, err := s.Get(ctx)
	if err != nil || second.Version == first.Version {
		t.Fatal("the edit was not read", err)
	}
	if got := version(); got != second.Version {
		t.Errorf("scores are compared with version %q, the file is %q", got, second.Version)
	}
	// Half written or gone for a moment: the last known version stays.
	if err := os.WriteFile(path, []byte("basics:\n  name: [Den"), 0o600); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Get(ctx); err != nil || d.LoadError == "" {
		t.Fatal(d.LoadError, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Get(ctx); err != nil || d.Exists {
		t.Fatal(d.Exists, err)
	}
	if got := version(); got != second.Version {
		t.Errorf("version %q after the file was gone, want %q", got, second.Version)
	}
}
