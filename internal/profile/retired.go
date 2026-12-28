package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// RetiredFileName holds the IDs of deleted entries, next to the profile. Packages cite
// facts by ID: with the ID of a deleted job given to the next employer, an old CV would
// print the work done at one under the other. Without the file IDs may come back.
const RetiredFileName = "profile.ids"

// idName is what an ID was given for; only the same may have it again (a CV read once more
// into an emptied profile).
func idName(name string) string {
	sum := sha256.Sum256([]byte(textnorm.Key(name)))
	return hex.EncodeToString(sum[:6])
}

// taken reports whether id belonged to something deleted that was not called name.
func (p *Profile) taken(id, name string) bool {
	if p.superseded(id) {
		return true
	}
	was, ok := p.retired[id]
	return ok && was != idName(name)
}

// superseded reports whether a sentence says it replaces the one with this ID: what is
// written anew would count as replaced.
func (p *Profile) superseded(id string) bool {
	in := func(bs []Bullet) bool {
		return slices.ContainsFunc(bs, func(b Bullet) bool { return b.Supersedes == id })
	}
	return slices.ContainsFunc(p.Experience, func(e Experience) bool { return in(e.Bullets) }) ||
		slices.ContainsFunc(p.Projects, func(e Project) bool { return in(e.Bullets) })
}

// citedIDs are the IDs a package can cite, each with what it stands for.
func citedIDs(p *Profile) map[string]string {
	m := map[string]string{}
	add := func(id, name string) {
		if id != "" {
			m[id] = idName(name)
		}
	}
	for _, e := range p.Education {
		add(e.ID, e.School)
	}
	for _, e := range p.Experience {
		add(e.ID, e.Company)
		for _, b := range e.Bullets {
			add(b.ID, b.Text)
		}
	}
	for _, e := range p.Projects {
		add(e.ID, e.Name)
		for _, b := range e.Bullets {
			add(b.ID, b.Text)
		}
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			add(s.ID, s.Name)
		}
	}
	for _, e := range p.Languages {
		add(e.ID, e.Language)
	}
	for _, e := range p.Certifications {
		add(e.ID, e.Name)
	}
	for _, e := range p.Licences {
		add(e.ID, e.Name+" "+e.Class)
	}
	return m
}

func (f File) retiredPath() string { return filepath.Join(filepath.Dir(f.Path), RetiredFileName) }

func (f File) readRetired() map[string]string {
	m := map[string]string{}
	if b, err := fsx.ReadFile(f.retiredPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil { // "null"
		m = map[string]string{}
	}
	return m
}

// retire tells p, which is to replace the active profile, the IDs of all that was deleted,
// with it or before. It reports whether p itself deletes something.
func (f File) retire(p *Profile) (deleted bool) {
	p.retired = f.readRetired()
	slug, err := f.readActive()
	if err != nil {
		return false
	}
	b, err := fsx.ReadFile(f.variantPath(slug))
	if err != nil {
		return false
	}
	old, err := Parse(string(b))
	if err != nil {
		return false
	}
	now := citedIDs(p)
	for id, name := range citedIDs(old) {
		if _, ok := now[id]; !ok && p.retired[id] != name {
			p.retired[id], deleted = name, true
		}
	}
	return deleted
}

// writeIDs stores the IDs of p, the active profile, when its file, written by hand, has not
// all of them. Given anew at every reading, they would shift with what a variant deletes.
func (f File) writeIDs(p *Profile) error {
	slug, err := f.readActive()
	if err != nil {
		return err
	}
	b, err := fsx.ReadFile(f.variantPath(slug))
	if err != nil {
		return err
	}
	if raw, err := decode(string(b)); err != nil || len(citedIDs(raw)) == len(citedIDs(p)) {
		return err
	}
	_, err = f.Save(p)
	return err
}

// retireVariant keeps back the IDs of a variant that is deleted.
func (f File) retireVariant(slug string) error {
	p, err := f.LoadVariant(slug)
	if err != nil {
		return nil // one that cannot be read can be deleted
	}
	now := map[string]string{}
	if cur, err := f.Load(); err == nil {
		now = citedIDs(cur)
	}
	changed := false
	for id, name := range citedIDs(p) {
		// What main deleted under this ID stays remembered: it may be typed again.
		if _, ok := p.retired[id]; !ok && now[id] != name {
			p.retired[id], changed = name, true
		}
	}
	if !changed {
		return nil
	}
	return f.writeRetired(p.retired)
}

func (f File) writeRetired(ids map[string]string) error {
	b, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return writeAtomic(f.retiredPath(), b)
}

// RestoreRetired adds the IDs of a backup's profile.ids, the restored packages cite them.
func (f File) RestoreRetired(from string) error {
	b, err := fsx.ReadFile(from)
	if err != nil {
		return err
	}
	var old map[string]string
	if json.Unmarshal(b, &old) != nil || len(old) == 0 {
		return nil
	}
	ids := f.readRetired()
	maps.Copy(ids, old)
	return f.writeRetired(ids)
}

// Parse is Parse for a text that is to replace the active profile.
func (f File) Parse(text string) (*Profile, error) {
	p, err := decode(text)
	if err != nil {
		return nil, err
	}
	f.retire(p)
	Normalize(p)
	return p, nil
}

// Normalize is Normalize for a profile that is to replace the active one.
func (f File) Normalize(p *Profile) {
	f.retire(p)
	Normalize(p)
}

// oldBulletID is the ID a deleted sentence with this text had under the item, or "".
func (p *Profile) oldBulletID(prefix, text string, used map[string]bool) string {
	name, found := idName(text), ""
	for id, was := range p.retired {
		if was == name && strings.HasPrefix(id, prefix) && !used[id] && !p.superseded(id) && (found == "" || id < found) {
			found = id
		}
	}
	return found
}
