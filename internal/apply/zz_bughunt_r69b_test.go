package apply

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 69, reviewer B.

// What the profile or the answer bank gave a package is stored in it. When the source
// says something else later, the package shows the old answer and does not say so.
func TestR69BAnswerOfAChangedSource(t *testing.T) {
	ctx := context.Background()
	may := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, key string
		before    func(*profile.Profile)
		change    func(*profile.Profile)
		at        time.Time
		old, want string
	}{
		{"control: pay in the preferences", QSalary, func(p *profile.Profile) { p.Preferences.SalaryExpectation = "40.000 TL" },
			func(p *profile.Profile) { p.Preferences.SalaryExpectation = "60.000 TL" }, may, "40.000 TL", "60.000 TL"},
		{"control: nothing changed", QSalary, func(p *profile.Profile) { p.Preferences.SalaryExpectation = "40.000 TL" },
			func(p *profile.Profile) {}, may, "40.000 TL", "40.000 TL"},
		{"pay in the answer bank", QSalary, func(p *profile.Profile) {
			p.Answers = []profile.Answer{profileAnswer("a.pay", "What are your salary expectations?", "40.000 TL")}
		}, func(p *profile.Profile) { p.Answers[0].Answer = "60.000 TL" }, may, "40.000 TL", "60.000 TL"},
		{"answer bank entry deleted", QSalary, func(p *profile.Profile) {
			p.Answers = []profile.Answer{profileAnswer("a.pay", "What are your salary expectations?", "40.000 TL")}
		}, func(p *profile.Profile) { p.Answers = nil }, may, "40.000 TL", ""},
		{"start date that has passed", QAvailability, func(p *profile.Profile) { p.Preferences.EarliestStart, p.Preferences.NoticePeriod = "2026-06", "" },
			func(p *profile.Profile) {}, may.AddDate(0, 3, 0), "I can start from June 2026.", "I can start immediately."},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			p, err := profile.Parse(testProfile)
			if err != nil {
				t.Fatal(err)
			}
			p.Answers = nil
			c.before(p)
			e.Profile = func() (*profile.Profile, error) { return p, nil }
			now := may
			e.Now = func() time.Time { return now }
			v, err := e.Generate(ctx, id, "en", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, c.key); got != c.old {
				t.Fatalf("setup: %q", got)
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			before := len(v.Warnings)
			c.change(p)
			now = c.at
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, c.key); got != c.want && !v.Stale && len(v.Warnings) == before {
				t.Errorf("the package gives %q, the profile gives %q now, and nothing says so", got, c.want)
			}
		})
	}
}

// The employer rewrites the posting after the package was made: the inbox says "the
// posting changed" beside the score, the package says nothing.
func TestR69BPackageOfARewrittenPosting(t *testing.T) {
	ctx := context.Background()
	const first = "Acme Robotics builds warehouse robots. Work with Go and Kubernetes."
	for _, c := range []struct {
		name, text string
		profile    bool
		told       bool
	}{
		{"control: posting unchanged", first, false, false},
		{"control: only a number in the posting changed", first + " 17", false, false},
		{"control: profile changed", first, true, true},
		{"posting rewritten", "Acme Robotics is looking for a field technician who drives to customers in Ankara, repairs forklifts at night and holds a driving licence.", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
				t.Fatal(err)
			}
			v, err := e.Get(ctx, id)
			if err != nil || v.Stale {
				t.Fatalf("setup: %v %v", v, err)
			}
			before := len(v.Warnings)
			j, err := e.Store.GetJob(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			j.DescriptionText = c.text
			if _, err := e.Store.ApplyFetch(ctx, "Acme Robotics", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			if c.profile {
				p, _ := e.Profile()
				p.Preferences.SalaryExpectation = "60.000 TL"
			}
			if v, err = e.Get(ctx, id); err != nil {
				t.Fatal(err)
			}
			if j, _ = e.Store.GetJob(ctx, id); j.DescriptionText != c.text {
				t.Fatalf("setup: text not taken: %q", j.DescriptionText)
			}
			if told := v.Stale || len(v.Warnings) > before; told != c.told {
				t.Errorf("told = %v, want %v (warnings %q)", told, c.told, v.Warnings)
			}
		})
	}
}

// "Show in folder" writes the letter, the answers and the CV text again each time. A
// file the user has finished in an editor meanwhile is overwritten without a word.
func TestR69BFileEditedInTheFolder(t *testing.T) {
	ctx := context.Background()
	const own = "Dear Ms Kaya,\n\nthank you for the call on Monday.\n"
	for _, c := range []struct {
		name, file string
	}{
		{"letter finished in an editor", "on-yazi.txt"},
		{"answers finished in an editor", "form-cevaplari.txt"},
		{"control: a file of the user's own", "notes.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id := newEngine(t, okRunner())
			if _, err := e.Binary(ctx); err != nil {
				t.Skip("typst not installed")
			}
			if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
				t.Fatal(err)
			}
			folder, _, err := e.WriteFiles(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(folder, c.file), []byte(own), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := e.WriteFiles(ctx, id); err != nil { // the folder is only shown again
				t.Fatal(err)
			}
			found := false
			files, _ := os.ReadDir(folder)
			for _, f := range files { // under any name
				b, _ := os.ReadFile(filepath.Join(folder, f.Name()))
				found = found || string(b) == own
			}
			if !found {
				t.Errorf("the text written into %s is gone", c.file)
			}
		})
	}
	// Control: a letter changed in the app reaches the folder (AP-6).
	e, id := newEngine(t, okRunner())
	if _, err := e.Binary(ctx); err != nil {
		t.Skip("typst not installed")
	}
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	folder, _, err := e.WriteFiles(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.SaveLetter(ctx, id, "New letter."); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.WriteFiles(ctx, id); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "on-yazi.txt")); string(b) != "New letter.\n" {
		t.Errorf("control: folder has %q", b)
	}
}

// Rewriting the CV takes "profile changed" away and says once that the letter is the
// older one. Opened again, the package says nothing, and a letter that was written
// after the change is called older.
func TestR69BOlderLetterIsToldLater(t *testing.T) {
	ctx := context.Background()
	want := i18n.L("apply.letterOlder")
	for _, c := range []struct {
		name                       string
		change, letterFirst, later bool
		told                       bool
	}{
		{"control: right after the rewrite", true, false, false, true},
		{"control: profile unchanged", false, false, true, false},
		{"package opened again", true, false, true, true},
		{"letter written after the change, before the CV", true, true, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, _, p := r64bPackage(t)
			if c.change {
				p.Experience[0].Bullets = p.Experience[0].Bullets[:1]
			}
			if c.letterFirst {
				if _, err := e.Regenerate(ctx, id, "letter", "", nil); err != nil {
					t.Fatal(err)
				}
			}
			v, err := e.Regenerate(ctx, id, "cv", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.later {
				if v, err = e.Get(ctx, id); err != nil {
					t.Fatal(err)
				}
			}
			if told := v.Stale || slices.Contains(v.Warnings, want); told != c.told {
				t.Errorf("older letter told = %v, want %v", told, c.told)
			}
		})
	}
}
