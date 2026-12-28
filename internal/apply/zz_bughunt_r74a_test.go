package apply

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 74, reviewer A. The variant of a package is still there, but its file cannot be read
// for now (a typo made in an editor). The package is then treated as one of a deleted
// variant, without a word: new answers move it to the variant in use for good.
func TestR74APackageOfAnUnreadableVariant(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		breakIt bool
	}{{"variant file with a typo", true}, {"control: readable", false}} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			f := profile.File{Path: filepath.Join(e.DataDir, profile.FileName)}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			p, err := profile.Parse(testProfile)
			must(err)
			p.Answers, p.Preferences.SalaryExpectation = nil, "40.000 TL"
			_, err = f.Save(p)
			must(err)
			must(f.CreateVariant("backend"))
			must(f.CreateVariant("warehouse"))
			must(f.SetActive("warehouse"))
			p.Preferences.SalaryExpectation, p.Experience = "25.000 TL", nil
			_, err = f.Save(p)
			must(err)
			must(f.SetActive("backend"))
			e.Profile, e.Variant = f.Load, f.ActiveName
			_, err = e.Generate(ctx, id, "en", "", nil)
			must(err)
			must(f.SetActive("warehouse"))
			path := filepath.Join(e.DataDir, profile.VariantsDirName, "backend.yaml")
			good, err := os.ReadFile(path)
			must(err)
			if c.breakIt {
				must(os.WriteFile(path, append([]byte("typo_here: 1\n"), good...), 0o600))
			}
			v, err := e.Get(ctx, id)
			must(err)
			text, err := e.PlainText(ctx, id)
			must(err)
			if !strings.Contains(text, "Added pagination") && len(v.Notices) == 0 {
				t.Errorf("the CV lost the experience and no notice says that the variant cannot be read (errors=%d)", v.FlagErrors)
			}
			_, regenErr := e.Regenerate(ctx, id, "answers", "", nil)
			must(os.WriteFile(path, good, 0o600)) // the user corrects the typo
			v, err = e.Get(ctx, id)
			must(err)
			if got := r64bAnswer(v, QSalary); v.ProfileVariant != "backend" || got != "40.000 TL" {
				t.Errorf("after the repair the package is of %q and asks for %q, want backend and 40.000 TL (regenerate: %v)", v.ProfileVariant, got, regenErr)
			}
		})
	}
}
