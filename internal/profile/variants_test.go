package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVariantLifecycle(t *testing.T) {
	dir := t.TempDir()
	f := File{Path: filepath.Join(dir, FileName)}
	if got := f.ActiveName(); got != DefaultVariant {
		t.Fatalf("initial active = %q", got)
	}
	if f.Exists() {
		t.Fatal("no profile file yet")
	}
	p := example(t)
	if _, err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	mainVersion := MatchVersion(p)

	// Creating a variant copies and normalizes the active profile.
	if err := f.CreateVariant("backend"); err != nil {
		t.Fatal(err)
	}
	if got := f.ActiveName(); got != DefaultVariant {
		t.Fatalf("create must not switch active: %q", got)
	}
	backendPath := filepath.Join(dir, VariantsDirName, "backend.yaml")
	raw, err := os.ReadFile(backendPath)
	if err != nil {
		t.Fatal(err)
	}
	bp, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := MatchVersion(bp); got != mainVersion {
		t.Fatalf("copy MatchVersion = %s, want %s", got, mainVersion)
	}

	list, err := f.ListVariants()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].IsDefault || !list[0].Active || list[1].Slug != "backend" || list[1].Active || !list[1].Exists || list[1].Error != "" {
		t.Fatalf("list = %+v", list)
	}

	// Invalid or duplicate slugs are refused.
	for _, slug := range []string{"", "Backend", "a b", "a_b", "../x", "main", "default", strings.Repeat("a", 33)} {
		if err := f.CreateVariant(slug); err == nil {
			t.Errorf("CreateVariant(%q) should fail", slug)
		}
	}
	if err := f.CreateVariant("backend"); err == nil {
		t.Fatal("existing variant must not be overwritten")
	}

	// Switching requires the variant to exist and writes an atomic pointer.
	if err := f.SetActive("ghost"); err == nil {
		t.Fatal("switching to a missing variant must fail")
	}
	if got := f.ActiveName(); got != DefaultVariant {
		t.Fatalf("failed switch changed active: %q", got)
	}
	if err := f.SetActive("backend"); err != nil {
		t.Fatal(err)
	}
	if got := f.ActiveName(); got != "backend" {
		t.Fatalf("active = %q", got)
	}
	pointerRaw, err := os.ReadFile(filepath.Join(dir, PointerFileName))
	if err != nil || strings.TrimSpace(string(pointerRaw)) != "backend" {
		t.Fatalf("pointer = %q, %v", pointerRaw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, PointerFileName+".tmp")); err == nil {
		t.Fatal("pointer temp file left behind")
	}

	// Save now edits only the active variant, with its own .bak.
	bp.Basics.Name = "Backend Profil"
	if _, err := f.Save(bp); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Save(bp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backendPath + ".bak"); err != nil {
		t.Fatal("variant backup missing")
	}
	if _, err := os.Stat(f.Path + ".bak"); err == nil {
		t.Fatal("saving a variant must not touch the default profile backup")
	}
	mainLoaded, err := func() (*Profile, error) {
		if err := f.SetActive(DefaultVariant); err != nil {
			t.Fatal(err)
		}
		return f.Load()
	}()
	if err != nil || mainLoaded.Basics.Name == "Backend Profil" {
		t.Fatalf("default profile changed: %+v %v", mainLoaded, err)
	}
	if err := f.SetActive("backend"); err != nil {
		t.Fatal(err)
	}
	backendLoaded, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if backendLoaded.Basics.Name != "Backend Profil" {
		t.Fatalf("variant name = %q", backendLoaded.Basics.Name)
	}
	// Editing facts changes the variant version only.
	backendLoaded.Projects[0].Bullets[0].Text = "Variant bullet"
	if _, err := f.Save(backendLoaded); err != nil {
		t.Fatal(err)
	}
	edited, _ := f.Load()
	if MatchVersion(edited) == mainVersion {
		t.Fatal("variant edit must change MatchVersion")
	}
	if err := f.SetActive(DefaultVariant); err != nil {
		t.Fatal(err)
	}
	mainAgain, _ := f.Load()
	if MatchVersion(mainAgain) != mainVersion {
		t.Fatal("default MatchVersion must be restored")
	}

	// Active variant cannot be deleted; switching away allows deletion.
	if err := f.SetActive("backend"); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteVariant("backend"); err == nil {
		t.Fatal("deleting the active variant must fail")
	}
	if err := f.DeleteVariant("main"); err == nil {
		t.Fatal("deleting main must fail")
	}
	if err := f.DeleteVariant("ghost"); err == nil {
		t.Fatal("deleting a missing variant must fail")
	}
	if err := f.SetActive(DefaultVariant); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteVariant("backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backendPath); !os.IsNotExist(err) {
		t.Fatalf("variant file still exists: %v", err)
	}
	if _, err := os.Stat(backendPath + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("variant backup still exists: %v", err)
	}
	list, err = f.ListVariants()
	if err != nil || len(list) != 1 || list[0].Slug != DefaultVariant || !list[0].Active {
		t.Fatalf("list after delete = %+v, %v", list, err)
	}
}

func TestVariantMissingAndCorruptActive(t *testing.T) {
	dir := t.TempDir()
	f := File{Path: filepath.Join(dir, FileName)}
	if err := os.WriteFile(filepath.Join(dir, PointerFileName), []byte("ghost\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := f.ActiveName(); got != "ghost" {
		t.Fatalf("active = %q", got)
	}
	if _, err := f.Load(); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("missing active variant error = %v", err)
	}
	if f.Exists() {
		t.Fatal("missing active variant must not exist")
	}
	list, err := f.ListVariants()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[1].Slug != "ghost" || !list[1].Active || list[1].Exists || list[1].Error == "" {
		t.Fatalf("list = %+v", list)
	}
	// Recover by switching back to main.
	if err := f.SetActive(DefaultVariant); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(); err != nil {
		t.Fatal(err)
	}

	// A corrupt variant file is listed with its error and fails clearly when active.
	if err := os.MkdirAll(filepath.Join(dir, VariantsDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := "schema_version: 1\nbasics:\n  nonsense_key: 1\n"
	if err := os.WriteFile(filepath.Join(dir, VariantsDirName, "broken.yaml"), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.SetActive("broken"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(); err == nil || !strings.Contains(err.Error(), "nonsense_key") {
		t.Fatalf("corrupt active variant error = %v", err)
	}
	list, err = f.ListVariants()
	if err != nil {
		t.Fatal(err)
	}
	var brokenInfo *VariantInfo
	for i := range list {
		if list[i].Slug == "broken" {
			brokenInfo = &list[i]
		}
	}
	if brokenInfo == nil || !brokenInfo.Active || brokenInfo.Error == "" {
		t.Fatalf("broken variant info = %+v (list %+v)", brokenInfo, list)
	}

	// A malformed pointer falls back for ActiveName but is a clear Load error.
	if err := os.WriteFile(filepath.Join(dir, PointerFileName), []byte("BAD SLUG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := f.ActiveName(); got != DefaultVariant {
		t.Fatalf("malformed pointer ActiveName = %q", got)
	}
	if _, err := f.Load(); err == nil || !strings.Contains(err.Error(), "işaretçi") {
		t.Fatalf("malformed pointer error = %v", err)
	}
	if list, err = f.ListVariants(); err != nil || len(list) != 2 {
		t.Fatalf("list with malformed pointer = %+v, %v", list, err)
	}
	if err := f.SetActive(DefaultVariant); err != nil {
		t.Fatal(err)
	}
}
