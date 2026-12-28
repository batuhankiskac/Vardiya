package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Variant storage: the default profile stays at File.Path ("main"); extra
// named variants live next to it in profiles/<slug>.yaml and share one
// active pointer file (profile.active). A missing/empty pointer means "main".
const (
	DefaultVariant  = "main"
	PointerFileName = "profile.active"
	VariantsDirName = "profiles"
	maxVariantSlug  = 32
)

var variantSlugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// VariantInfo is one row of the variant picker on the Profile screen.
type VariantInfo struct {
	Slug      string `json:"slug"`
	IsDefault bool   `json:"isDefault"`
	Active    bool   `json:"active"`
	Exists    bool   `json:"exists"`
	Error     string `json:"error"`
}

func validSlugShape(slug string) error {
	if len(slug) == 0 || len(slug) > maxVariantSlug || !variantSlugPattern.MatchString(slug) {
		return i18n.NewError("profile.variantNameMustBe1")
	}
	return nil
}

// validExtraSlug checks names of additional variants: "main" is the default
// file and "default" is reserved.
func validExtraSlug(slug string) error {
	if err := validSlugShape(slug); err != nil {
		return err
	}
	if slug == DefaultVariant || slug == "default" {
		return i18n.NewError("profile.isAReservedNameChoose", slug)
	}
	return nil
}

func validActiveSlug(slug string) error {
	if err := validSlugShape(slug); err != nil {
		return err
	}
	if slug == "default" {
		return errors.New(`"default" ayrılmış bir addır`)
	}
	return nil
}

// IsVariantSlug reports whether slug is a valid name for an extra variant.
func IsVariantSlug(slug string) bool { return validExtraSlug(slug) == nil }

// IsActiveSlug reports whether slug is valid in the active pointer ("main" allowed).
func IsActiveSlug(slug string) bool { return validActiveSlug(slug) == nil }

func (f File) pointerPath() string { return filepath.Join(filepath.Dir(f.Path), PointerFileName) }
func (f File) variantsDir() string { return filepath.Join(filepath.Dir(f.Path), VariantsDirName) }

func (f File) variantPath(slug string) string {
	if slug == "" || slug == DefaultVariant {
		return f.Path
	}
	return filepath.Join(f.variantsDir(), slug+".yaml")
}

// readActive returns the active variant slug, defaulting to "main" when the
// pointer file is missing or empty. A malformed pointer is an error.
func (f File) readActive() (string, error) {
	b, err := fsx.ReadFile(f.pointerPath())
	if errors.Is(err, os.ErrNotExist) {
		return DefaultVariant, nil
	}
	if err != nil {
		return "", fmt.Errorf(i18n.L("profile.couldNotReadTheActive"), err)
	}
	slug := strings.TrimSpace(string(b))
	if slug == "" {
		return DefaultVariant, nil
	}
	if err := validActiveSlug(slug); err != nil {
		return "", fmt.Errorf(i18n.L("profile.theActiveProfilePointerIs"), err)
	}
	return slug, nil
}

// ActiveName returns the active variant slug ("main" by default). A broken
// pointer falls back to "main" here; Load reports the pointer error instead.
func (f File) ActiveName() string {
	slug, err := f.readActive()
	if err != nil || slug == "" {
		return DefaultVariant
	}
	return slug
}

// ActivePath is the file backing the active variant. It points at the
// default file when the pointer is missing or unreadable.
func (f File) ActivePath() string {
	slug, err := f.readActive()
	if err != nil {
		return f.Path
	}
	return f.variantPath(slug)
}

// writeAtomic writes data to path through a temp file in the same directory.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if t, err := filepath.EvalSymlinks(path); err == nil {
		path = t // a linked profile stays where the user keeps it
	}
	tmp := path + ".tmp"
	if err := fsx.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := fsx.Rename(tmp, path); err != nil {
		_ = fsx.Remove(tmp)
		return err
	}
	return nil
}

// HasVariant reports whether the file of a variant is there. One that cannot be read counts.
func (f File) HasVariant(slug string) bool {
	_, err := os.Stat(f.variantPath(slug))
	return !errors.Is(err, os.ErrNotExist)
}

func fileExists(path string) bool {
	st, err := fsx.Lstat(path)
	if err == nil && st.Mode()&os.ModeSymlink != 0 {
		_, err = os.Stat(path)
	}
	return err == nil
}

func profileFileError(path string) error {
	b, err := fsx.ReadFile(path)
	if err != nil {
		return err
	}
	if _, err := Parse(string(b)); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

// ListVariants lists "main" plus every stored variant, marking the active one.
// Corrupt variant files stay listed with Error set instead of hiding the rest.
func (f File) ListVariants() ([]VariantInfo, error) {
	active, activeErr := f.readActive()
	if activeErr != nil {
		active = "" // keep the list usable so the user can switch back to main
	}
	def := VariantInfo{Slug: DefaultVariant, IsDefault: true, Active: active == DefaultVariant, Exists: fileExists(f.Path)}
	if def.Exists {
		if err := profileFileError(f.Path); err != nil {
			def.Error = err.Error()
		}
	}
	out := []VariantInfo{def}

	entries, err := os.ReadDir(f.variantsDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf(i18n.L("profile.couldNotReadTheVariants"), err)
	}
	seen := map[string]bool{DefaultVariant: true}
	var extra []VariantInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".yaml") {
			continue
		}
		slug := strings.TrimSuffix(name, ".yaml")
		if validExtraSlug(slug) != nil || seen[slug] {
			continue
		}
		seen[slug] = true
		vi := VariantInfo{Slug: slug, Active: active == slug, Exists: true}
		if err := profileFileError(f.variantPath(slug)); err != nil {
			vi.Error = err.Error()
		}
		extra = append(extra, vi)
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i].Slug < extra[j].Slug })
	out = append(out, extra...)
	// The pointer may name a variant whose file is missing.
	if active != "" && active != DefaultVariant && !seen[active] {
		out = append(out, VariantInfo{Slug: active, Active: true, Error: i18n.L("profile.variantFileMissing")})
	}
	return out, nil
}

// CreateVariant copies the active profile (normalized) to a new named variant.
// It does not switch the active pointer; call SetActive for that.
func (f File) CreateVariant(slug string) error {
	if err := validExtraSlug(slug); err != nil {
		return err
	}
	path := f.variantPath(slug)
	if _, err := os.Stat(path); err == nil {
		return i18n.NewError("profile.variantExists", slug)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	p, err := f.Load()
	if err != nil {
		return err
	}
	Normalize(p)
	if issues := Validate(p); HasErrors(issues) {
		return i18n.NewError("profile.theProfileIsInvalidFix")
	}
	if err := f.writeIDs(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text, err := Marshal(p)
	if err != nil {
		return err
	}
	return writeAtomic(path, []byte(text))
}

// SetActive validates the variant exists (or is "main") and writes the
// active pointer atomically.
func (f File) SetActive(slug string) error {
	if err := validActiveSlug(slug); err != nil {
		return err
	}
	if slug != DefaultVariant {
		if _, err := os.Stat(f.variantPath(slug)); errors.Is(err, os.ErrNotExist) {
			return i18n.NewError("profile.variantNotFound", slug)
		} else if err != nil {
			return err
		}
	}
	return writeAtomic(f.pointerPath(), []byte(slug+"\n"))
}

// DeleteVariant removes an inactive named variant (and its backup). The
// default profile and the active variant are never deleted.
func (f File) DeleteVariant(slug string) error {
	if slug == DefaultVariant {
		return i18n.NewError("profile.mainNotDeletable")
	}
	if err := validExtraSlug(slug); err != nil {
		return err
	}
	active, err := f.readActive()
	if err != nil {
		return err
	}
	if active == slug {
		return i18n.NewError("profile.theActiveVariantCannotBe", slug)
	}
	path := f.variantPath(slug)
	if err := f.retireVariant(slug); err != nil {
		return err
	}
	if err := fsx.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return i18n.NewError("profile.variantNotFound", slug)
		}
		return err
	}
	_ = fsx.Remove(path + ".bak")
	return nil
}
