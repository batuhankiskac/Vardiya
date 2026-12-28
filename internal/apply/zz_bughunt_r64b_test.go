package apply

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 64, reviewer B.

// r64bRunner fails the tasks named in fail, as a provider at its limit does.
type r64bRunner struct {
	*fakeRunner
	fail map[string]bool
}

func (r *r64bRunner) Run(ctx context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	if r.fail[t.Name] {
		return llm.Response{}, errors.New("rate limit")
	}
	return r.fakeRunner.Run(ctx, t, req)
}

func r64bPackage(t *testing.T) (*Engine, int64, *r64bRunner, *profile.Profile) {
	t.Helper()
	r := &r64bRunner{fakeRunner: okRunner(), fail: map[string]bool{}}
	e, id := newEngine(t, r.fakeRunner)
	e.LLM = r
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	p.Preferences.SalaryExpectation = "40.000 TL"
	e.Profile = func() (*profile.Profile, error) { return p, nil }
	if _, err := e.Generate(context.Background(), id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	return e, id, r, p
}

func r64bAnswer(v *View, key string) string {
	for _, a := range v.AnswerViews {
		if a.Key == key {
			return a.Text
		}
	}
	return ""
}

// The whole package is written again after the pay in the profile changed, and the
// call for the answers fails: "profile changed" goes, the old pay stays.
func TestR64BAnswersAfterFailedCall(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name       string
		change     bool
		fail       bool
		userEdit   string
		wantSalary string
	}{
		{"profile changed, answers call fails", true, true, "", "60.000 TL"},
		{"control: answers call works", true, false, "", "60.000 TL"},
		{"control: profile unchanged, call fails", false, true, "", "40.000 TL"},
		{"control: the user's own text stays", true, true, "45.000 TL net", "45.000 TL net"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, r, p := r64bPackage(t)
			if v, _ := e.Get(ctx, id); r64bAnswer(v, QSalary) != "40.000 TL" {
				t.Fatalf("setup: salary = %q", r64bAnswer(v, QSalary))
			}
			if c.userEdit != "" {
				if _, err := e.SaveAnswers(ctx, id, []AnswerEdit{{Key: QSalary, Text: c.userEdit}}); err != nil {
					t.Fatal(err)
				}
			}
			if c.change {
				p.Preferences.SalaryExpectation = "60.000 TL"
				if v, _ := e.Get(ctx, id); !v.Stale {
					t.Fatal("setup: not stale after the change")
				}
			}
			r.fail["apply_answers"] = c.fail
			v, err := e.Generate(ctx, id, "en", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, QSalary); got != c.wantSalary {
				t.Errorf("salary = %q, want %q (stale=%v, warnings=%q)", got, c.wantSalary, v.Stale, v.Warnings)
			}
			if got := r64bAnswer(v, QExperience); !strings.Contains(got, "Go REST service") {
				t.Errorf("generated answer lost: %q", got)
			}
		})
	}
}

// The letter of before the change is kept, "profile changed" goes, and nothing
// says that the letter is the older one (Regenerate "cv" does say it).
func TestR64BKeptLetterIsTold(t *testing.T) {
	ctx := context.Background()
	want := i18n.L("apply.letterOlder")
	for _, c := range []struct {
		name          string
		change, local bool
		noLetter      bool
		told          bool
	}{
		{"local package, profile changed", true, true, false, true},
		{"letter call fails, profile changed", true, false, false, true},
		{"control: profile unchanged", false, true, false, false},
		{"control: there is no letter", true, true, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, r, p := r64bPackage(t)
			if c.noLetter {
				if _, err := e.SaveLetter(ctx, id, ""); err != nil {
					t.Fatal(err)
				}
			}
			if c.change {
				p.Experience[0].Bullets = p.Experience[0].Bullets[:1]
				p.Preferences.SalaryExpectation = "60.000 TL"
			}
			r.fail["apply_letter"] = true
			var v *View
			var err error
			if c.local {
				v, err = e.GenerateLocal(ctx, id, "en", "")
			} else {
				v, err = e.Generate(ctx, id, "en", "", nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			if v.Stale {
				t.Fatal("still marked as stale")
			}
			b, _ := json.Marshal(v.Warnings)
			if told := strings.Contains(strings.Join(v.Warnings, " "), want); told != c.told {
				t.Errorf("older letter told = %v, want %v; letter kept = %v; warnings = %s", told, c.told, v.Letter.Text != "", b)
			}
		})
	}
	// The way that does tell.
	e, id, _, p := r64bPackage(t)
	p.Preferences.SalaryExpectation = "60.000 TL"
	v, err := e.Regenerate(ctx, id, "cv", "", nil)
	if err != nil || !strings.Contains(strings.Join(v.Warnings, " "), want) {
		t.Fatalf("control: Regenerate cv: %v %v", v, err)
	}
}
