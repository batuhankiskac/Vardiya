package apply

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

func TestBughuntAP2(t *testing.T) {
	p, lx := fixtureProfile(t)
	p.Experience[0].Bullets[0].Text = "Sayfa yükleme süresini %40 azalttı."
	if fl := Check(lx, "Reduced page load time by 40%.", bulletCorpus(p, "exp.atolye.b1")); HasErrors(fl) {
		t.Errorf("true percentage rejected: %v", kinds(fl))
	}
	p.Experience[0].Bullets[0].Text = "40 ekran tasarladı."
	if fl := Check(lx, "Ekran hatalarını %40 azalttı.", bulletCorpus(p, "exp.atolye.b1")); !HasErrors(fl) {
		t.Errorf("invented percentage passed: %v", kinds(fl))
	}
}

func TestBughuntAP3(t *testing.T) {
	p, lx := fixtureProfile(t) // header span 2025-07..2025-08; no 7 anywhere else
	if fl := Check(lx, "Led training for 7 new hires.", bulletCorpus(p, "exp.atolye.b1")); !containsKind(fl, FlagNumber) {
		t.Errorf("invented count passed on the strength of the start month: %v", kinds(fl))
	}
}

func TestBughuntAP4(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Basics.Phone = "+90 555 123 45 67"
	fl := LetterFlags(p, modelJob("Go"), Letter{Text: "I supervised 45 people at Acme Robotics.", FactIDs: []string{"exp.atolye.b1"}})
	if !containsKind(fl, FlagNumber) {
		t.Errorf("invented headcount grounded by phone digits: %v", kinds(fl))
	}
}

func containsKind(fs []Flag, k string) bool {
	for _, f := range fs {
		if f.Kind == k {
			return true
		}
	}
	return false
}

type hookRunner struct {
	*fakeRunner
	hook func(name string)
}

func (h hookRunner) Run(ctx context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	if h.hook != nil {
		h.hook(t.Name)
	}
	return h.fakeRunner.Run(ctx, t, req)
}

func TestBughuntAP5(t *testing.T) {
	ctx := context.Background()
	r := hookRunner{fakeRunner: okRunner()}
	e, id := newEngine(t, &r)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	r.hook = func(n string) {
		if n == "apply_letter" { // user edits a bullet while the letter is being rewritten
			if _, err := e.SaveCV(ctx, id, []BulletEdit{{FactID: "exp.atolye.b1", Text: "MY EDIT"}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	v, err := e.Regenerate(ctx, id, "letter", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Bullets) != 1 || v.Bullets[0].Text != "MY EDIT" {
		t.Errorf("CV edit lost after letter regeneration: %+v", v.Bullets)
	}
}

func TestBughuntAP6(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	ctx := context.Background()
	e, id := newEngine(t, okRunner())
	fake := filepath.Join(t.TempDir(), "typst")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo typst 0; exit 0; fi\nfor a; do out=$a; done\necho %PDF > \"$out\"\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.Store.SetSetting(ctx, SettingTypstPath, fake); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	folder, _, err := e.WriteFiles(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.SaveLetter(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.WriteFiles(ctx, id); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, "on-yazi.txt")); err == nil {
		t.Errorf("stale cover letter left in the folder: %.60q", b)
	}
}

func TestBughuntAP7(t *testing.T) {
	p, lx := fixtureProfile(t)
	p.Experience[0].Bullets[0].Text = "1,5 milyon kayıtlık veri tabanını taşıdı."
	if fl := Check(lx, "Migrated a database of 1.5 million records.", bulletCorpus(p, "exp.atolye.b1")); HasErrors(fl) {
		t.Errorf("true figure rejected: %v", kinds(fl))
	}
}

func TestBughuntAP8(t *testing.T) {
	ctx := context.Background()
	r := hookRunner{fakeRunner: okRunner()}
	e, id := newEngine(t, &r)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	r.hook = func(n string) {
		if n == "apply_letter" {
			if err := e.Delete(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, _ = e.Regenerate(ctx, id, "letter", "", nil)
	if v, _ := e.Get(ctx, id); v != nil {
		t.Errorf("deleted package came back")
	}
}

// AP-5, status: "applied" set while a section is regenerated must survive.
func TestBughuntAP5Status(t *testing.T) {
	ctx := context.Background()
	r := hookRunner{fakeRunner: okRunner()}
	e, id := newEngine(t, &r)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	r.hook = func(n string) {
		if n == "apply_letter" {
			if _, err := e.SetStatus(ctx, id, StatusApplied); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, run := range map[string]func() (*View, error){
		"regenerate": func() (*View, error) { return e.Regenerate(ctx, id, "letter", "", nil) },
		"generate":   func() (*View, error) { return e.Generate(ctx, id, "en", "", nil) },
	} {
		if _, err := e.SetStatus(ctx, id, StatusDraft); err != nil {
			t.Fatal(err)
		}
		v, err := run()
		if err != nil {
			t.Fatal(err)
		}
		if v.Status != StatusApplied || v.Job.UserState != "applied" {
			t.Errorf("%s: status = %q, job state = %q", name, v.Status, v.Job.UserState)
		}
	}
}

// AP-4: quoting the candidate's own phone number is not an invented number.
func TestBughuntAP4Phone(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Basics.Phone = "+90 555 123 45 67"
	for _, txt := range []string{"Reach me at +90 555 123 45 67.", "Reach me at 0555 123 45 67."} {
		if fl := LetterFlags(p, modelJob("Go"), Letter{Text: txt, FactIDs: []string{"exp.atolye.b1"}}); containsKind(fl, FlagNumber) {
			t.Errorf("%q: %v", txt, kinds(fl))
		}
	}
}

// Edge cases of the number reader changed for AP-2, AP-3 and AP-7.
func TestBughuntAPNumbers(t *testing.T) {
	for in, want := range map[string][]string{
		"%40": {"40%"}, "40%": {"40%"}, "% 40": {"40%"}, "50% 40": {"50%", "40"}, "1,5 milyon": {"1500000"}, "1.5M": {"1500000"},
		"12 bin": {"12000"}, "15.07.2025": {"2025"}, "07/2025": {"2025"}, "2025-07-15": {"2025"}, "2019-2021": {"2019", "2021"},
		"3 million": {"3000000"}, "7 kişi": {"7"},
	} {
		var got []string
		for _, n := range numbersIn(in) {
			got = append(got, n.norm)
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("numbersIn(%q) = %v, want %v", in, got, want)
		}
	}
}
