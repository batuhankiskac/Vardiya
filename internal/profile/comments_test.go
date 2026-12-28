package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A save in the form keeps what the user noted in the file, also a second time.
func TestSaveKeepsComments(t *testing.T) {
	f := File{Path: filepath.Join(t.TempDir(), FileName)}
	if err := os.WriteFile(f.Path, []byte(`# my file
basics:
  name: Ada # legal name
  # ask before giving this away
  phone: "1"
experience:
  # the best one
  - company: Migros
    role: Kasiyer
    bullets:
      - text: "Kasa #1 kapattım" # check
  - id: exp.gone
    company: Gone
    # from the reference letter
    role: Garson
skills:
  - name: a
    items:
      - name: Go
# last words
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Bir", "İki"} {
		p, err := f.Load()
		if err != nil {
			t.Fatal(err)
		}
		p.Basics.Name = name
		if len(p.Experience) > 1 {
			p.Experience = p.Experience[:1]
		}
		if _, err := f.Save(p); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f.Path)
		for _, c := range []string{"# my file", "# legal name", "# ask before", "# the best one", "# check", "# from the reference letter", "# last words", name, "Kasa #1"} {
			if strings.Count(string(b), c) != 1 {
				t.Errorf("%s: %q is there %d times in\n%s", name, c, strings.Count(string(b), c), b)
			}
		}
		if q, err := f.Load(); err != nil || q.Basics.Name != name || len(q.Experience) != 1 {
			t.Errorf("%v %v", q, err)
		}
	}
	// In the text itself a comment can be taken out.
	p, _ := f.Load()
	if _, err := f.SaveText(p, "basics: {name: Ada}\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f.Path); strings.Contains(string(b), "# ") {
		t.Errorf("still there:\n%s", b)
	}
}
