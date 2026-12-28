package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func r75aSave(t *testing.T, src string, edit func(*Profile)) string {
	t.Helper()
	f := File{Path: filepath.Join(t.TempDir(), FileName)}
	if err := os.WriteFile(f.Path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(p)
	}
	if _, err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Round 75, reviewer A. The comment behind a list written in one line is gone after a save:
// the library does not write the line comment of a list that is now in block style.
func TestR75ACommentBehindAListInOneLine(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"cities", "basics: {name: Ada}\npreferences:\n  cities: [Ankara, İzmir] # KEEP\n"},
		{"skills", "basics: {name: Ada}\nskills:\n  - name: a\n    items: [{name: Go}, {name: R}] # KEEP\n"},
		// controls
		{"control: above the list", "basics: {name: Ada}\npreferences:\n  # KEEP\n  cities: [Ankara, İzmir]\n"},
		{"control: a list in lines", "basics: {name: Ada}\npreferences:\n  cities: # KEEP\n    - Ankara\n    - İzmir\n"},
		{"control: behind a value", "basics:\n  name: Ada # KEEP\n"},
		{"control: a value that is gone", "basics:\n  name: Ada\n  phone: \"\" # KEEP\n"},
	} {
		if out := r75aSave(t, c.src, nil); strings.Count(out, "# KEEP") != 1 {
			t.Errorf("%s: the comment is there %d times in\n%s", c.name, strings.Count(out, "# KEEP"), out)
		}
	}
}

// Links and skill groups have no ID, so keepComments goes by their place: when the first is
// deleted in the form, its comment stands beside the second one.
func TestR75ACommentOfADeletedEntry(t *testing.T) {
	const src = `basics:
  name: Ada
  links:
    - label: GitHub # fine to share
      url: https://github.com/ada
    - label: Blog # never send this one
      url: https://blog.example
skills:
  - name: Strong # daily use
    items:
      - name: Go
  - name: Weak # rusty
    items:
      - name: R
experience:
  - id: exp.a
    company: Migros # first job
    role: Kasiyer
  - id: exp.b
    company: Nero # second job
    role: Garson
`
	first := func(p *Profile) {
		p.Basics.Links, p.Skills, p.Experience = p.Basics.Links[1:], p.Skills[1:], p.Experience[1:]
	}
	for _, c := range []struct {
		name       string
		edit       func(*Profile)
		line, note string // no line with line may have the note
	}{
		{"link", first, "Blog", "fine to share"},
		{"skill group", first, "Weak", "daily use"},
		{"control: experience with an ID", first, "Nero", "first job"},
		{"control: nothing deleted, link", nil, "Blog", "fine to share"},
		{"control: nothing deleted, group", nil, "Weak", "daily use"},
	} {
		out := r75aSave(t, src, c.edit)
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, c.line) && strings.Contains(l, c.note) {
				t.Errorf("%s: the comment of the deleted entry stands at another: %q", c.name, l)
			}
		}
	}
}
