package apply

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 71, reviewer B. A section of a package is written for minutes. When the user
// switches to another profile variant meanwhile, the answers the profile gives (pay,
// start) are taken from that one, in a package that says it is of the first.
func TestR71BVariantSwitchedDuringRegenerate(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, section string
		sw            string // variant active when the model answers
		pay           string // pay of the first variant after the package was made
		want          string
	}{
		{"cv, switched", "cv", "warehouse", "40.000 TL", "40.000 TL"},
		{"control: cv, not switched", "cv", "backend", "40.000 TL", "40.000 TL"},
		{"control: cv, not switched, pay changed", "cv", "backend", "50.000 TL", "50.000 TL"},
		{"control: letter, switched", "letter", "warehouse", "40.000 TL", "40.000 TL"},
		{"control: answers, switched", "answers", "warehouse", "40.000 TL", "40.000 TL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := &switchingRunner{fakeRunner: okRunner(), onCall: func(string) {}}
			e, id := newEngine(t, r.fakeRunner)
			e.LLM = r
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
			prof["backend"].Preferences.SalaryExpectation = c.pay
			r.onCall = func(string) { active = c.sw }
			if _, err = e.Regenerate(ctx, id, c.section, "", nil); err != nil {
				t.Fatal(err)
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, QSalary); v.ProfileVariant != "backend" || got != c.want {
				t.Errorf("package of %q asks for %q, want %q", v.ProfileVariant, got, c.want)
			}
		})
	}
}

// The variant a package was made with is deleted. Its answers follow no profile any more:
// the user corrects the pay in the answer bank, the package keeps the old one, and neither
// "profile changed" nor a warning is shown.
func TestR71BPackageOfADeletedVariant(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name         string
		variant      string // the package is made with
		delete       bool
		change, told bool
	}{
		{"variant deleted, pay corrected", "warehouse", true, true, true},
		{"control: variant deleted, nothing changed", "warehouse", true, false, false},
		{"control: made with the main profile, pay corrected", profile.DefaultVariant, false, true, true},
		{"control: variant still there, another one active", "warehouse", false, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			f := profile.File{Path: filepath.Join(e.DataDir, "profile.yaml")}
			p, err := profile.Parse(testProfile)
			if err != nil {
				t.Fatal(err)
			}
			p.Answers = []profile.Answer{profileAnswer("a.pay", "What are your salary expectations?", "40.000 TL")}
			if _, err := f.Save(p); err != nil {
				t.Fatal(err)
			}
			if err := f.CreateVariant("warehouse"); err != nil {
				t.Fatal(err)
			}
			if err := f.SetActive(c.variant); err != nil {
				t.Fatal(err)
			}
			e.Profile, e.Variant = f.Load, f.ActiveName
			v, err := e.Generate(ctx, id, "en", "", nil)
			if err != nil || r64bAnswer(v, QSalary) != "40.000 TL" {
				t.Fatalf("setup: %v %v", v, err)
			}
			if err := f.SetActive(profile.DefaultVariant); err != nil {
				t.Fatal(err)
			}
			if c.delete {
				if err := f.DeleteVariant("warehouse"); err != nil {
					t.Fatal(err)
				}
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			before := len(v.Warnings)
			if c.change {
				p.Answers[0].Answer = "60.000 TL"
				if _, err := f.Save(p); err != nil {
					t.Fatal(err)
				}
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if told := r64bAnswer(v, QSalary) == "60.000 TL" || v.Stale || len(v.Warnings) > before; told != c.told {
				t.Errorf("package gives %q; new pay or a notice = %v, want %v", r64bAnswer(v, QSalary), told, c.told)
			}
		})
	}
}
