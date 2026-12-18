package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A profile.yaml that does not parse must still come back from Get (with the
// raw text and the error) so the Profile screen can open the YAML tab.
func TestGetBrokenProfileReturnsRawYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), profile.FileName)
	broken := "schema_version: 1\nbasics:\n  name: Ayşe\n  nonsense_key: 1\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewProfileService(profile.File{Path: path}, nil, nil)
	doc, err := s.Get(context.Background())
	if err != nil {
		t.Fatalf("Get must not fail on a parse error: %v", err)
	}
	if doc.LoadError == "" || !strings.Contains(doc.LoadError, "nonsense_key") || doc.YAML != broken || doc.Profile != nil || !doc.Exists {
		t.Fatalf("doc = %+v", doc)
	}
	// The healthy path is unchanged.
	if err := os.WriteFile(path, []byte("schema_version: 1\nbasics:\n  name: Ayşe\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err = s.Get(context.Background())
	if err != nil || doc.LoadError != "" || doc.Profile == nil {
		t.Fatalf("healthy doc = %+v err=%v", doc, err)
	}
}

func newVariantProfileService(t *testing.T) (*ProfileService, *store.Store, profile.File, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := profile.File{Path: filepath.Join(dir, profile.FileName)}
	return NewProfileService(f, st, nil), st, f, dir
}

func savedProfile() profile.Profile {
	p := *profile.New()
	p.Projects = []profile.Project{{Name: "A", Bullets: []profile.Bullet{{Text: "one"}}}}
	return p
}

func TestProfileVariantsServiceLifecycle(t *testing.T) {
	ctx := context.Background()
	s, st, f, dir := newVariantProfileService(t)
	if res := s.Save(ctx, savedProfile()); !res.OK {
		t.Fatalf("save: %+v", res)
	}
	mainDoc, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mainVersion := mainDoc.Version

	list, err := s.Variants(ctx)
	if err != nil || len(list) != 1 || list[0].Slug != profile.DefaultVariant || !list[0].Active {
		t.Fatalf("variants = %+v, %v", list, err)
	}
	// Creating copies the active profile and makes the copy active.
	doc, err := s.CreateVariant(ctx, "backend")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != mainVersion || f.ActiveName() != "backend" {
		t.Fatalf("created doc version/active: %s %s", doc.Version, f.ActiveName())
	}
	if v, _ := st.GetSetting(ctx, store.SettingProfileVersion); v != mainVersion {
		t.Fatalf("setting after create = %q, want %q", v, mainVersion)
	}
	if _, err := s.CreateVariant(ctx, "backend"); err == nil {
		t.Fatal("duplicate variant must fail")
	}
	if _, err := s.CreateVariant(ctx, "Bad Slug"); err == nil {
		t.Fatal("invalid variant slug must fail")
	}

	// Deleting the active variant is refused.
	if err := s.DeleteVariant(ctx, "backend"); err == nil {
		t.Fatal("deleting active variant must fail")
	}

	// Editing the variant changes its version and updates setting.
	next := *doc.Profile
	next.Projects[0].Bullets[0].Text = "backend bullet"
	res := s.Save(ctx, next)
	if !res.OK || res.Doc.Version == mainVersion {
		t.Fatalf("variant save: %+v", res)
	}
	backendVersion := res.Doc.Version
	if v, _ := st.GetSetting(ctx, store.SettingProfileVersion); v != backendVersion {
		t.Fatalf("setting after save = %q, want %q", v, backendVersion)
	}

	// Switching back restores the default version; switching again restores variant.
	mainDoc, err = s.SetActiveVariant(ctx, profile.DefaultVariant)
	if err != nil || mainDoc.Version != mainVersion {
		t.Fatalf("switch main: %+v %v", mainDoc, err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingProfileVersion); v != mainVersion {
		t.Fatalf("setting after switch main = %q, want %q", v, mainVersion)
	}
	if _, err := s.SetActiveVariant(ctx, "ghost"); err == nil {
		t.Fatal("switching to missing variant must fail")
	}
	if f.ActiveName() != profile.DefaultVariant {
		t.Fatalf("failed switch changed active: %s", f.ActiveName())
	}
	backendDoc, err := s.SetActiveVariant(ctx, "backend")
	if err != nil || backendDoc.Version != backendVersion {
		t.Fatalf("switch backend: %+v %v", backendDoc, err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingProfileVersion); v != backendVersion {
		t.Fatalf("setting after switch backend = %q, want %q", v, backendVersion)
	}

	// A corrupt variant cannot be activated and leaves the previous variant active.
	if err := os.WriteFile(filepath.Join(dir, profile.VariantsDirName, "broken.yaml"), []byte("schema_version: 1\nbasics:\n  nonsense_key: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetActiveVariant(ctx, "broken"); err == nil {
		t.Fatal("activating a corrupt variant must fail")
	}
	if f.ActiveName() != "backend" {
		t.Fatalf("active after failed corrupt switch = %s", f.ActiveName())
	}

	// ServiceStartup reflects the active variant's version.
	_ = st.SetSetting(ctx, store.SettingProfileVersion, "stale")
	other := NewProfileService(f, st, nil)
	if err := other.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if v, _ := st.GetSetting(ctx, store.SettingProfileVersion); v != backendVersion {
		t.Fatalf("startup setting = %q, want %q", v, backendVersion)
	}

	// Inactive variant can be deleted, and then switching to it fails.
	if _, err := s.SetActiveVariant(ctx, profile.DefaultVariant); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteVariant(ctx, "backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetActiveVariant(ctx, "backend"); err == nil {
		t.Fatal("deleted variant must not be selectable")
	}
	list, err = s.Variants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if v.Slug == "backend" && v.Exists && v.Error == "" {
			t.Fatalf("deleted variant still listed as healthy: %+v", v)
		}
	}
}

func TestProfileVariantsBrokenActiveState(t *testing.T) {
	ctx := context.Background()
	s, _, _, dir := newVariantProfileService(t)
	if res := s.Save(ctx, savedProfile()); !res.OK {
		t.Fatalf("save: %+v", res)
	}
	// Pointer to a missing variant: Get surfaces the error instead of crashing.
	if err := os.WriteFile(filepath.Join(dir, profile.PointerFileName), []byte("ghost\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx); err == nil {
		t.Fatal("Get must fail for a missing active variant file")
	}
	// Switching back to main recovers.
	if _, err := s.SetActiveVariant(ctx, profile.DefaultVariant); err != nil {
		t.Fatal(err)
	}
	if doc, err := s.Get(ctx); err != nil || doc.Profile == nil {
		t.Fatalf("recovered doc = %+v err=%v", doc, err)
	}

	// Active variant whose YAML is corrupt: Get keeps the raw text for repair.
	if err := os.MkdirAll(filepath.Join(dir, profile.VariantsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, profile.VariantsDirName, "broken.yaml"), []byte("schema_version: 1\nbasics:\n  nonsense_key: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, profile.PointerFileName), []byte("broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := s.Get(ctx)
	if err != nil {
		t.Fatalf("Get must surface broken variant as LoadError: %v", err)
	}
	if doc.LoadError == "" || doc.Profile != nil || !strings.Contains(doc.YAML, "nonsense_key") {
		t.Fatalf("broken variant doc = %+v", doc)
	}
}
