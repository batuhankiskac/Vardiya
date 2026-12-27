package profile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// profile.yaml is a link into a synced folder. The app reads it there (Exists
// and the backup follow the link), so a save has to go there as well.
func TestBughuntR47SaveKeepsLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights")
	}
	dir, synced := t.TempDir(), t.TempDir()
	real := filepath.Join(synced, "profile.yaml")
	f := File{Path: filepath.Join(dir, FileName)}
	p := New()
	p.Basics.Name, p.Basics.Email = "Ada", "a@example.com"
	text, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, f.Path); err != nil {
		t.Fatal(err)
	}
	p.Basics.City = "Izmir"
	if _, err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(real)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Izmir") {
		t.Error("the saved change is not in the linked file")
	}
	if st, err := os.Lstat(f.Path); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the save replaced the link by a file of its own")
	}
}
