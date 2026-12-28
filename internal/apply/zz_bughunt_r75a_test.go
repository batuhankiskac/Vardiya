package apply

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 75, reviewer A. The PDF of a package is refused while its variant cannot be read, as
// it would lack parts. The CV in the other language is not: it goes into the folder without
// the experience.
func TestR75AOtherLanguageOfAnUnreadableVariant(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst not installed")
	}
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
			_, err = f.Save(p)
			must(err)
			must(f.CreateVariant("backend"))
			must(f.CreateVariant("warehouse"))
			must(f.SetActive("warehouse"))
			p.Experience = nil
			_, err = f.Save(p)
			must(err)
			must(f.SetActive("backend"))
			e.Profile, e.Variant = f.Load, f.ActiveName
			_, err = e.Generate(ctx, id, "en", "", nil)
			must(err)
			must(f.SetActive("warehouse"))
			if c.breakIt {
				path := filepath.Join(e.DataDir, profile.VariantsDirName, "backend.yaml")
				good, err := os.ReadFile(path)
				must(err)
				must(os.WriteFile(path, append([]byte("typo_here: 1\n"), good...), 0o600))
			}
			_, _, _, pdfErr := e.RenderPDF(ctx, id)
			if (pdfErr != nil) != c.breakIt {
				t.Fatalf("setup: the PDF of the package: %v", pdfErr)
			}
			for _, lang := range []string{"en", "tr"} {
				v, err := e.LangVariant(ctx, id, lang, false)
				if err != nil && !c.breakIt {
					t.Fatal(err)
				}
				if err == nil && !strings.Contains(v.Text, "Atölye") {
					t.Errorf("%s: a CV without the experience was written to %s", lang, filepath.Base(v.Path))
				}
			}
		})
	}
}
