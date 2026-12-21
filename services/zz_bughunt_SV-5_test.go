package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SV-5 (services/profile.go:108-109) claims CreateVariant is a partial write
// with no cleanup: the variant file is created, then SetActive/Load can fail,
// and the file stays on disk although the UI reported an error — a retry with
// the same name then fails with "bu adda varyant zaten var".
//
// Correct behavior: a CreateVariant that returns an error leaves no partial
// variant behind, so retrying with the same slug succeeds.
func TestBughuntSV5(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := profile.File{Path: filepath.Join(dir, profile.FileName)}
	s := NewProfileService(f, st, nil)

	p := *profile.New()
	p.Projects = []profile.Project{{Name: "A", Bullets: []profile.Bullet{{Text: "one"}}}}
	if res := s.Save(ctx, p); !res.OK {
		t.Fatalf("save: %+v", res)
	}

	// Inject a failure into SetActive: writeAtomic writes <pointer>.tmp
	// before renaming, so a directory at that path makes the pointer write
	// fail after the variant file has already been created.
	obstruction := filepath.Join(dir, profile.PointerFileName+".tmp")
	if err := os.Mkdir(obstruction, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVariant(ctx, "backend"); err == nil {
		t.Fatal("expected the injected SetActive failure")
	}
	// Evidence of the partial write: the variant file is on disk although the
	// call failed.
	variantPath := filepath.Join(dir, profile.VariantsDirName, "backend.yaml")
	if _, err := os.Stat(variantPath); err == nil {
		t.Logf("partial write left behind: %s exists although CreateVariant returned an error", variantPath)
	}

	// Remove the obstruction and retry: correct behavior is that the retry
	// succeeds (a failed create leaves nothing behind).
	if err := os.Remove(obstruction); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVariant(ctx, "backend"); err != nil {
		t.Errorf("retry after a failed CreateVariant fails: %v (partial write left behind; the user cannot retry with the same name)", err)
	}
}
