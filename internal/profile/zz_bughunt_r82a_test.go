package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func r82aFile(t *testing.T) (File, func(*Profile) *Profile) {
	f := File{Path: filepath.Join(t.TempDir(), FileName)}
	return f, func(p *Profile) *Profile {
		t.Helper()
		if is, err := f.Save(p); err != nil {
			t.Fatal(err, is)
		}
		p, err := f.Load()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
}

// The user strengthens a sentence, deletes the old one, and later writes the old one again.
func TestR82AReplacedSentenceWrittenAgain(t *testing.T) {
	for _, c := range []struct{ name, text string }{
		{"control: another sentence", "Planned the shifts."},
		{"the old sentence again", "Cooked for guests."},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, save := r82aFile(t)
			p := New()
			p.Basics.Name = "Ada Example"
			p.Experience = []Experience{{Company: "Hotel Adler", Role: "Cook", Bullets: []Bullet{{Text: "Cooked for guests."}}}}
			p = save(p)
			if _, err := AddStrengthened(p, []Strengthened{{BulletID: p.Experience[0].Bullets[0].ID, Text: "Cooked for 200 guests a day."}}); err != nil {
				t.Fatal(err)
			}
			p = save(p)
			p.Experience[0].Bullets = p.Experience[0].Bullets[1:]
			p = save(p)
			p.Experience[0].Bullets = append(p.Experience[0].Bullets, Bullet{Text: c.text})
			p = save(p)
			b := p.Experience[0].Bullets[1]
			if by := SupersededBy(p)[b.ID]; by != "" {
				t.Errorf("the sentence just written (%s) counts as replaced by %s", b.ID, by)
			}
			if s := PromptText(p, time.Now()); !strings.Contains(s, c.text) {
				t.Errorf("not in the profile the model reads:\n%s", s)
			}
		})
	}
}

// An entry written into profile.yaml with an editor, without an ID, after one was deleted in the app.
func TestR82AEntryAddedInAnEditor(t *testing.T) {
	const more = "experience:\n  - company: Hotel Krone\n    role: Waiter\n    bullets:\n      - text: Served.\n"
	for _, editor := range []bool{false, true} {
		t.Run(map[bool]string{false: "control: YAML tab", true: "editor"}[editor], func(t *testing.T) {
			f, save := r82aFile(t)
			p := New()
			p.Basics.Name = "Ada Example"
			p.Experience = []Experience{{Company: "Hotel Adler", Role: "Cook", Bullets: []Bullet{{Text: "Cooked."}}}}
			p = save(p)
			old := p.Experience[0].ID
			p.Experience = nil
			p = save(p)
			text, _ := Marshal(p)
			text += more
			var err error
			if editor {
				if err = os.WriteFile(f.Path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				p, err = f.Load()
			} else {
				p, err = f.Parse(text)
			}
			if err != nil {
				t.Fatal(err)
			}
			p = save(p)
			if p.Experience[0].ID == old {
				t.Errorf("Hotel Krone has %s, the ID of Hotel Adler", old)
			}
		})
	}
}

// All rows pass at ba01792.
func TestR82AControls(t *testing.T) {
	base := func() *Profile {
		p := New()
		p.Basics.Name = "Ada Example"
		p.Experience = []Experience{{Company: "Acme", Role: "Cook", Bullets: []Bullet{{Text: "Cooked."}, {Text: "Baked."}}}, {Company: "Acme", Role: "Chef", Bullets: []Bullet{{Text: "Led."}}}}
		p.Skills = []SkillGroup{{Name: "Tools", Items: []Skill{{Name: "Excel"}, {Name: "Word"}}}}
		p.Languages = []Language{{Language: "German", Level: "B2"}}
		p.Certifications = []Certification{{Name: "First aid"}}
		return p
	}
	for _, damage := range []string{"", "null", "{", `{"exp.acme": 5}`, "[1]"} {
		t.Run("profile.ids "+damage, func(t *testing.T) {
			f, save := r82aFile(t)
			p := save(base())
			if damage != "" {
				if err := os.WriteFile(f.retiredPath(), []byte(damage), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			v, before := MatchVersion(p), *p
			p.Experience, p.Skills, p.Languages, p.Certifications = nil, nil, nil, nil
			p = save(p)
			undo := before // undo after the save: the entries come back with their IDs
			if q := save(&undo); MatchVersion(q) != v {
				t.Error("undo after saving changed the version")
			}
			q := save(p)
			q.Experience, q.Skills, q.Languages, q.Certifications = nil, nil, nil, nil
			save(q)
			if q = save(base()); MatchVersion(q) != v { // typed again
				t.Errorf("typed again: %+v", q.Experience)
			}
			if q = save(q); MatchVersion(q) != v {
				t.Error("saving again changed the version")
			}
			text, _ := f.Text(q, "")
			r, err := f.Parse(text)
			if err != nil || MatchVersion(r) != v {
				t.Error("the text of the YAML tab changes the profile", err)
			}
		})
	}
}
