package profile

import (
	"path/filepath"
	"strings"
	"testing"
)

// R81B-1 and PF-2: the ID of something deleted goes only to the same thing.
func TestR81RetiredIDs(t *testing.T) {
	f := File{Path: filepath.Join(t.TempDir(), FileName)}
	save := func(p *Profile) *Profile {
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
	p := New()
	p.Basics.Name = "Ada Example"
	p.Experience = []Experience{{Company: "Hotel Adler", Role: "Cook", Bullets: []Bullet{{Text: "Cooked."}, {Text: "Baked."}}}}
	p = save(p)
	id := p.Experience[0].ID
	p.Experience[0].Bullets = p.Experience[0].Bullets[:1]
	p = save(p)
	p.Experience[0].Bullets = append(p.Experience[0].Bullets, Bullet{Text: "Served."})
	p = save(p)
	if got := p.Experience[0].Bullets[1].ID; got != id+".b3" {
		t.Errorf("new sentence got %s, the ID of the deleted one is %s.b2", got, id)
	}
	p.Experience[0].Company = "Hotel Adler Berlin"
	if p = save(p); p.Experience[0].ID != id {
		t.Errorf("a corrected name changed the ID to %s", p.Experience[0].ID)
	}
	p.Experience = nil
	p = save(p)
	text, _ := Marshal(p)
	y, err := f.Parse(text + "experience:\n  - company: Hotel Krone\n    role: Cook\n    bullets:\n      - text: Washed.\n")
	if err != nil {
		t.Fatal(err)
	}
	if y.Experience[0].ID == id {
		t.Errorf("another employer got %s", id)
	}
	p.Experience = []Experience{{Company: "Hotel Adler Berlin", Role: "Cook", Bullets: []Bullet{{Text: "New."}, {Text: "Served."}, {Text: "Cooked."}}}}
	p = save(p)
	e := p.Experience[0]
	if e.ID != id || e.Bullets[1].ID != id+".b3" || e.Bullets[2].ID != id+".b1" || e.Bullets[0].ID == id+".b2" {
		t.Errorf("the same employer added again: %+v", e)
	}
	if text, _ = Marshal(p); strings.Contains(text, "retired") {
		t.Error("retired IDs are in the profile file")
	}
}
