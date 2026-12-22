package store

import (
	"os"
	"path/filepath"
	"testing"
)

// The data folder is below the user's home, and account names may contain '#'
// ("C#Dev") or '%'. The path goes into the SQLite URI unescaped, so another
// file is opened; a staged restore or reset then replaces a file nobody opens.
func TestBughuntR13BDatabasePathWithURICharacters(t *testing.T) {
	for _, name := range []string{"c#dev", "100%41"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "vardiya.db")
		st, err := Open(p)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		st.Close()
		if _, err := os.Stat(p); err != nil {
			t.Errorf("Open(%q) created its database somewhere else", p)
		}
	}
}
