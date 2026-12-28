package profile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/yamlone"
)

// FileName is the profile file inside the data dir.
const FileName = "profile.yaml"

// Parse decodes YAML into a normalized profile. Unknown keys are an error
// (a typo in a hand-edited key would otherwise silently drop data).
func Parse(text string) (*Profile, error) {
	p, err := decode(text)
	if err != nil {
		return nil, err
	}
	Normalize(p)
	return p, nil
}

func decode(text string) (*Profile, error) {
	var p Profile
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		if errors.Is(err, io.EOF) {
			return New(), nil // empty document
		}
		return nil, yamlError(err)
	}
	if line, err := yamlone.Second(dec); err != nil {
		return nil, yamlError(err)
	} else if line > 0 {
		return nil, i18n.NewError("profile.yaml.second", line)
	}
	ownIDs(&p)
	return &p, nil
}

// ownIDs takes an ID that is there twice from the later one, and Normalize gives a new one:
// a block copied by hand would put the work at one employer under the other on the CV.
func ownIDs(p *Profile) {
	seen := map[string]bool{}
	own := func(id *string) {
		if *id = strings.TrimSpace(*id); seen[*id] {
			*id = ""
		}
		seen[*id] = *id != ""
	}
	for i := range p.Education {
		own(&p.Education[i].ID)
	}
	for i := range p.Experience {
		own(&p.Experience[i].ID)
		for k := range p.Experience[i].Bullets {
			own(&p.Experience[i].Bullets[k].ID)
		}
	}
	for i := range p.Projects {
		own(&p.Projects[i].ID)
		for k := range p.Projects[i].Bullets {
			own(&p.Projects[i].Bullets[k].ID)
		}
	}
	for i := range p.Skills {
		for k := range p.Skills[i].Items {
			own(&p.Skills[i].Items[k].ID)
		}
	}
	for i := range p.Languages {
		own(&p.Languages[i].ID)
	}
	for i := range p.Certifications {
		own(&p.Certifications[i].ID)
	}
	for i := range p.Licences {
		own(&p.Licences[i].ID)
	}
	for i := range p.Answers {
		own(&p.Answers[i].ID)
	}
}

var (
	reYAMLField = regexp.MustCompile(`^line (\d+): field (.+) not found in type `)
	reYAMLType  = regexp.MustCompile(`^line (\d+): cannot unmarshal `)
	reYAMLTwice = regexp.MustCompile(`^line (\d+): mapping key (.+) already defined at line (\d+)`)
	reYAMLLine  = regexp.MustCompile(`^yaml: line (\d+): `)
)

// yamlError says in the user's language what the YAML library found, with the line.
func yamlError(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		if m := reYAMLLine.FindStringSubmatch(err.Error()); m != nil {
			return i18n.NewError("profile.yaml.syntax", m[1])
		}
		return i18n.NewError("profile.yaml.unreadable")
	}
	var lines []string
	for _, e := range te.Errors {
		if m := reYAMLField.FindStringSubmatch(e); m != nil {
			e = i18n.L("profile.yaml.unknownField", m[1], m[2])
		} else if m := reYAMLType.FindStringSubmatch(e); m != nil {
			e = i18n.L("profile.yaml.wrongType", m[1])
		} else if m := reYAMLTwice.FindStringSubmatch(e); m != nil {
			e = i18n.L("profile.yaml.duplicate", m[1], m[2], m[3])
		}
		lines = append(lines, e)
	}
	return errors.New(strings.Join(lines, "; "))
}

// Marshal renders the profile as YAML.
func Marshal(p *Profile) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(p); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// File persists the profile at Path.
type File struct{ Path string }

// Exists reports whether the active profile file is present.
func (f File) Exists() bool {
	return fileExists(f.ActivePath())
}

// Load reads the active variant ("main" by default); a missing default file
// yields an empty profile while a missing named variant is an error.
func (f File) Load() (*Profile, error) {
	slug, err := f.readActive()
	if err != nil {
		return nil, err
	}
	p, err := f.LoadVariant(slug)
	if errors.Is(err, os.ErrNotExist) {
		if slug == DefaultVariant {
			return New(), nil
		}
		return nil, i18n.NewError("profile.activeProfileVariantNotFound", slug)
	}
	return p, err
}

// LoadVariant reads the file of a variant, active or not. The error of a missing one is
// os.ErrNotExist.
func (f File) LoadVariant(slug string) (*Profile, error) {
	path := f.variantPath(slug)
	b, err := fsx.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := decode(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	p.retired = f.readRetired()
	Normalize(p)
	return p, nil
}

// Save validates, then writes the active variant atomically (temp file +
// rename), keeping the previous version as <file>.bak next to it. Validation
// errors are returned and nothing is written. The comments in the file stay.
func (f File) Save(p *Profile) ([]Issue, error) {
	old, _ := fsx.ReadFile(f.ActivePath())
	return f.SaveText(p, string(old))
}

// Text is p as YAML with the comments of written, or of the active file without it.
func (f File) Text(p *Profile, written string) (string, error) {
	text, err := Marshal(p)
	if err == nil && written != "" {
		return keepComments(text, written), nil
	}
	if old, rerr := fsx.ReadFile(f.ActivePath()); err == nil && rerr == nil {
		text = keepComments(text, string(old))
	}
	return text, err
}

// SaveText is Save with the comments of written, the text p was read from.
func (f File) SaveText(p *Profile, written string) ([]Issue, error) {
	slug, err := f.readActive()
	if err != nil {
		return nil, err
	}
	deleted := f.retire(p)
	Normalize(p)
	issues := Validate(p)
	if HasErrors(issues) {
		return issues, i18n.NewError("profile.theProfileIsInvalidFix")
	}
	text, err := Marshal(p)
	if err != nil {
		return issues, err
	}
	text = keepComments(text, written)
	path := f.variantPath(slug)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return issues, err
	}
	if deleted { // first: an ID kept back for nothing does no harm
		if err := f.writeRetired(p.retired); err != nil {
			return issues, err
		}
	}
	if old, err := fsx.ReadFile(path); err == nil {
		_ = fsx.WriteFile(path+".bak", old, 0o600)
	}
	if err := writeAtomic(path, []byte(text)); err != nil {
		return issues, err
	}
	return issues, nil
}
