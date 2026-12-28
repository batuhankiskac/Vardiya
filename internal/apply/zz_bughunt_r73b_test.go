package apply

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 73, reviewer B. A package of one profile variant, looked at and sent while another
// one is active: the experience the other one lacks is listed in the editor, but the PDF
// and the plain text leave it out without a word.
func TestR73BCVOfAnotherVariant(t *testing.T) {
	ctx := context.Background()
	const bullet = "Added pagination"
	for _, c := range []struct {
		name   string
		active string // variant active when the CV is read
		drop   bool   // the other variant lacks the experience
	}{
		{"other variant without the experience", "warehouse", true},
		{"control: other variant with the same experience", "warehouse", false},
		{"control: variant of the package", "backend", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			f := profile.File{Path: filepath.Join(e.DataDir, profile.FileName)}
			p, err := profile.Parse(testProfile)
			if err != nil {
				t.Fatal(err)
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err = f.Save(p)
			must(err)
			must(f.CreateVariant("backend"))
			must(f.CreateVariant("warehouse"))
			if c.drop {
				must(f.SetActive("warehouse"))
				p.Experience = nil
				_, err = f.Save(p)
				must(err)
			}
			must(f.SetActive("backend"))
			e.Profile, e.Variant = f.Load, f.ActiveName
			_, err = e.Generate(ctx, id, "en", "", nil)
			must(err)
			must(f.SetActive(c.active))
			v, err := e.Get(ctx, id)
			must(err)
			listed := false
			for _, b := range v.BulletViews {
				listed = listed || strings.Contains(b.Text, bullet)
			}
			text, err := e.PlainText(ctx, id)
			must(err)
			if printed := strings.Contains(text, bullet); listed != printed {
				t.Errorf("editor lists the bullet: %v, CV has it: %v\nstale=%v errors=%d warnings=%q\n%s", listed, printed, v.Stale, v.FlagErrors, v.Warnings, text)
			}
		})
	}
}

// Only the letter is written again while another variant is active. The CV and the answers are
// still of the first one, but the package now says it is of the second and takes its pay.
func TestR73BLetterOfAnotherVariant(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, section, active string
		pay                   string
	}{
		{"letter under another variant", "letter", "warehouse", "40.000 TL"},
		{"control: letter under the same variant", "letter", "backend", "40.000 TL"},
		{"control: nothing written under another variant", "", "warehouse", "40.000 TL"},
		{"control: CV under another variant", "cv", "warehouse", "25.000 TL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			prof := map[string]*profile.Profile{}
			for v, pay := range map[string]string{"backend": "40.000 TL", "warehouse": "25.000 TL"} {
				p, err := profile.Parse(testProfile)
				if err != nil {
					t.Fatal(err)
				}
				p.Answers, p.Preferences.SalaryExpectation = nil, pay
				prof[v] = p
			}
			active := "backend"
			e.Variant = func() string { return active }
			e.Profile = func() (*profile.Profile, error) { return prof[active], nil }
			v, err := e.Generate(ctx, id, "en", "", nil)
			if err != nil || r64bAnswer(v, QSalary) != "40.000 TL" {
				t.Fatalf("setup: %v %v", v, err)
			}
			active = c.active
			if c.section != "" {
				if _, err = e.Regenerate(ctx, id, c.section, "", nil); err != nil {
					t.Fatal(err)
				}
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, QSalary); got != c.pay {
				t.Errorf("pay in the form answers = %q, want %q (package says variant %q)", got, c.pay, v.ProfileVariant)
			}
		})
	}
}
