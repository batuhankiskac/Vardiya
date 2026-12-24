package sources

import (
	"embed"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

//go:embed bundled
var bundledFS embed.FS

// Origins of a declarative source.
const (
	DeclOriginBundled = "bundled" // embedded in the binary
	DeclOriginUser    = "user"    // <app data>/sources/*.yaml
)

const declMaxFiles = 100 // definition files read from the user folder

// DeclEntry is one definition file: valid (Def set) or broken (Err set).
type DeclEntry struct {
	File   string `json:"file"`
	Origin string `json:"origin"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Error  string `json:"error"`
	Def    *Def   `json:"-"`

	raw    []byte // of a file that could not be parsed
	reason error  // any other error
}

// message is Error in the current language: the files are read before the
// language is known, and the user can change it.
func (e DeclEntry) message() string {
	if e.reason != nil {
		return e.reason.Error()
	}
	if e.Error != "" {
		if _, err := ParseDef(e.raw); err != nil {
			return err.Error()
		}
	}
	return e.Error
}

// DeclCatalog is everything found at startup. A broken file never stops the
// app: it becomes an entry with Error set, shown on the Sources screen.
type DeclCatalog struct {
	Dir     string // user folder (may not exist yet)
	Entries []DeclEntry
}

// BundledFS returns the embedded definitions folder.
func BundledFS() fs.FS {
	sub, err := fs.Sub(bundledFS, "bundled")
	if err != nil {
		return bundledFS
	}
	return sub
}

// LoadDeclared reads bundled definitions first, then the user folder.
// bundled may be nil; userDir may be "" or missing.
func LoadDeclared(bundled fs.FS, userDir string) *DeclCatalog {
	c := &DeclCatalog{Dir: userDir}
	seen := map[string]string{} // id -> file that owns it
	add := func(file, origin string, b []byte, readErr error) {
		e := DeclEntry{File: file, Origin: origin}
		var d *Def
		err := readErr
		if err == nil {
			if d, err = ParseDef(b); err != nil {
				e.raw = b
			}
		}
		if err == nil {
			if prev, dup := seen[d.ID]; dup {
				err = i18n.Errorf("sources.decl.idInUse", d.ID, prev)
			}
		}
		if err != nil {
			e.Error = err.Error()
			if e.raw == nil {
				e.reason = err
			}
		} else {
			e.Def, e.ID, e.Name = d, d.ID, d.Name
			seen[d.ID] = file
		}
		c.Entries = append(c.Entries, e)
	}
	if bundled != nil {
		names, _ := fs.Glob(bundled, "*.yaml")
		sort.Strings(names)
		for _, n := range names {
			b, err := fs.ReadFile(bundled, n)
			add(n, DeclOriginBundled, b, err)
		}
	}
	if userDir != "" {
		dirEntries, err := os.ReadDir(userDir)
		count := 0
		for _, de := range dirEntries { // ReadDir sorts by name
			name := de.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if strings.HasPrefix(name, ".") || (ext != ".yaml" && ext != ".yml") {
				continue
			}
			if count++; count > declMaxFiles {
				add(name, DeclOriginUser, nil, i18n.Errorf("sources.decl.tooManyFiles", declMaxFiles))
				continue
			}
			if !de.Type().IsRegular() { // no symlinks, no directories
				add(name, DeclOriginUser, nil, i18n.Errorf("sources.decl.notRegularFile"))
				continue
			}
			b, rerr := readLimited(filepath.Join(userDir, name))
			add(name, DeclOriginUser, b, rerr)
		}
		_ = err // a missing folder simply means no user sources
	}
	return c
}

// readLimited reads at most DeclMaxFileBytes+1 bytes so an oversized file is
// rejected by ParseDef without loading all of it.
func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, DeclMaxFileBytes+1))
}

// Companies returns the store entries of the valid definitions.
func (c *DeclCatalog) Companies() []model.Company {
	if c == nil {
		return nil
	}
	var out []model.Company
	for _, e := range c.Entries {
		if e.Def != nil {
			out = append(out, e.Def.Company())
		}
	}
	return out
}

// Register adds an adapter for every valid definition to reg.
func (c *DeclCatalog) Register(reg Registry) {
	if c == nil {
		return
	}
	for _, e := range c.Entries {
		if e.Def != nil {
			reg[e.Def.ATSID()] = &Declarative{Def: e.Def}
		}
	}
}

// Lookup returns the valid entry for a company slug.
func (c *DeclCatalog) Lookup(slug string) (DeclEntry, bool) {
	if c == nil {
		return DeclEntry{}, false
	}
	for _, e := range c.Entries {
		if e.Def != nil && model.DeclPrefix+e.ID == slug {
			return e, true
		}
	}
	return DeclEntry{}, false
}

// List returns the entries with their errors in the current UI language.
func (c *DeclCatalog) List() []DeclEntry {
	out := append([]DeclEntry{}, c.Entries...)
	for i := range out {
		out[i].Error = out[i].message()
	}
	return out
}
