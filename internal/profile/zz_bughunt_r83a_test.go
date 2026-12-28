package profile

import (
	"os"
	"path/filepath"
	"testing"
)

// profile.yaml written by hand has no IDs; the app gives them at every reading. A variant
// made from it has them in its file.
func TestR83AVariantOfAHandWrittenProfileDeleted(t *testing.T) {
	const text = "basics:\n  name: Ada Example\nexperience:\n  - company: Hotel Adler\n    role: Cook\n    bullets:\n      - text: Cooked for guests.\n      - text: Trained two apprentices.\n"
	for _, c := range []struct {
		name         string
		edit, delete bool
	}{
		{"control: variant not changed, deleted", false, true},
		{"control: sentence changed, variant kept", true, false},
		{"sentence changed, variant deleted", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := File{Path: filepath.Join(t.TempDir(), FileName)}
			if err := os.WriteFile(f.Path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			before, err := f.Load()
			must(err)
			must(f.CreateVariant("chef"))
			must(f.SetActive("chef"))
			v, err := f.Load()
			must(err)
			if c.edit {
				v.Experience[0].Bullets[0].Text = "Cooked for 200 guests a day."
			}
			_, err = f.Save(v)
			must(err)
			must(f.SetActive("main"))
			if c.delete {
				must(f.DeleteVariant("chef"))
			}
			now, err := f.Load()
			must(err)
			if MatchVersion(now) != MatchVersion(before) {
				t.Error("main, which nobody touched, has another version: every score and package is outdated")
			}
			for i, b := range before.Experience[0].Bullets {
				for _, n := range now.Experience[0].Bullets {
					if n.ID == b.ID && n.Text != b.Text {
						t.Errorf("%s was %q and is now %q", b.ID, b.Text, n.Text)
					}
				}
				if now.Experience[0].Bullets[i].ID != b.ID {
					t.Errorf("%q had %s, now %s", b.Text, b.ID, now.Experience[0].Bullets[i].ID)
				}
			}
		})
	}
}

// The same without deleting the variant: the changed sentence is deleted in it.
func TestR83AHandWrittenProfileBesideAVariant(t *testing.T) {
	const text = "basics:\n  name: Ada Example\nexperience:\n  - company: Hotel Adler\n    role: Cook\n    bullets:\n      - text: Cooked for guests.\n      - text: Trained two apprentices.\n"
	for _, edit := range []bool{false, true} {
		t.Run(map[bool]string{false: "control: sentence deleted as it was", true: "changed, then deleted"}[edit], func(t *testing.T) {
			f := File{Path: filepath.Join(t.TempDir(), FileName)}
			if err := os.WriteFile(f.Path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			before, _ := f.Load()
			_ = f.CreateVariant("chef")
			_ = f.SetActive("chef")
			v, _ := f.Load()
			if edit {
				v.Experience[0].Bullets[0].Text = "Cooked for 200 guests a day."
				if _, err := f.Save(v); err != nil {
					t.Fatal(err)
				}
			}
			v.Experience[0].Bullets = v.Experience[0].Bullets[1:]
			if _, err := f.Save(v); err != nil {
				t.Fatal(err)
			}
			_ = f.SetActive("main")
			now, err := f.Load()
			if err != nil {
				t.Fatal(err)
			}
			if MatchVersion(now) != MatchVersion(before) {
				t.Errorf("main has other IDs now: %+v", now.Experience[0].Bullets)
			}
		})
	}
}

// A sentence deleted in main and typed again gets its ID back, whatever a variant had made of it.
func TestR83ADeletedSentenceTypedAgainAfterVariant(t *testing.T) {
	for _, del := range []bool{false, true} {
		t.Run(map[bool]string{false: "control: variant kept", true: "variant deleted"}[del], func(t *testing.T) {
			f, save := r82aFile(t)
			p := New()
			p.Basics.Name = "Ada Example"
			p.Experience = []Experience{{Company: "Hotel Adler", Role: "Cook", Bullets: []Bullet{{Text: "Cooked for guests."}, {Text: "Trained two apprentices."}}}}
			p = save(p)
			id := p.Experience[0].Bullets[0].ID
			_ = f.CreateVariant("chef")
			_ = f.SetActive("chef")
			v, _ := f.Load()
			v.Experience[0].Bullets[0].Text = "Cooked for 200 guests a day."
			save(v)
			_ = f.SetActive("main")
			p, _ = f.Load()
			p.Experience[0].Bullets = p.Experience[0].Bullets[1:]
			p = save(p)
			if del {
				if err := f.DeleteVariant("chef"); err != nil {
					t.Fatal(err)
				}
			}
			p, _ = f.Load()
			p.Experience[0].Bullets = append(p.Experience[0].Bullets, Bullet{Text: "Cooked for guests."})
			p = save(p)
			if got := p.Experience[0].Bullets[1].ID; got != id {
				t.Errorf("the sentence had %s, now %s: a package made before no longer prints it", id, got)
			}
		})
	}
}
