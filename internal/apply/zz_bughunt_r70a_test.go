package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 70, reviewer A.

const r70aOther = "Acme Robotics is looking for a field technician who drives to customers in Ankara, repairs forklifts at night and holds a driving licence."

func r70aRewrite(t *testing.T, e *Engine, id int64) {
	t.Helper()
	ctx := context.Background()
	j, err := e.Store.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	j.DescriptionText = r70aOther
	if _, err := e.Store.ApplyFetch(ctx, "Acme Robotics", "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	if j, _ = e.Store.GetJob(ctx, id); j.DescriptionText != r70aOther {
		t.Fatalf("setup: text not taken")
	}
}

// The package shows (and exports) the pay of today without storing it. Marked as applied
// in the tracker, it goes back to the pay it was stored with: not what was sent.
func TestR70ASentAnswerGoesBack(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name            string
		change, tracker bool
		want            string
	}{
		{"applied in the tracker", true, true, "60.000 TL"},
		{"control: applied in the package", true, false, "60.000 TL"},
		{"control: pay unchanged", false, true, "40.000 TL"},
	} {
		e, id, _, p := r64bPackage(t)
		if c.change {
			p.Preferences.SalaryExpectation = "60.000 TL"
		}
		v, err := e.Get(ctx, id)
		if err != nil || r64bAnswer(v, QSalary) != c.want {
			t.Fatalf("setup: %v %q", err, r64bAnswer(v, QSalary))
		}
		if c.tracker {
			err = e.Store.SetUserState(ctx, id, model.StateApplied)
		} else {
			_, err = e.SetStatus(ctx, id, StatusApplied)
		}
		if err != nil {
			t.Fatal(err)
		}
		p.Preferences.SalaryExpectation = "75.000 TL" // later, for other applications
		if !c.change {
			p.Preferences.SalaryExpectation = "40.000 TL"
		}
		if v, err = e.Get(ctx, id); err != nil {
			t.Fatal(err)
		}
		if got := r64bAnswer(v, QSalary); got != c.want {
			t.Errorf("%s: the sent package says %q, sent was %q", c.name, got, c.want)
		}
	}
}

// An application marked in the tracker is sent: "rewrite before you send it" is wrong.
func TestR70ANoticeOfASentPackage(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		mark func(*Engine, int64) error
		told bool
	}{
		{"applied in the tracker", func(e *Engine, id int64) error { return e.Store.SetUserState(ctx, id, model.StateApplied) }, false},
		{"control: applied in the package", func(e *Engine, id int64) error { _, err := e.SetStatus(ctx, id, StatusApplied); return err }, false},
		{"control: not sent", func(*Engine, int64) error { return nil }, true},
	} {
		e, id, _, _ := r64bPackage(t)
		if err := c.mark(e, id); err != nil {
			t.Fatal(err)
		}
		r70aRewrite(t, e, id)
		v, err := e.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if told := len(v.Notices) > 0; told != c.told {
			t.Errorf("%s: notices %q, want some = %v", c.name, v.Notices, c.told)
		}
	}
}

// r70aRunner lets something happen while the model writes.
type r70aRunner struct {
	Runner
	during map[string]func()
}

func (r *r70aRunner) Run(ctx context.Context, task llm.Task, req llm.Request) (llm.Response, error) {
	resp, err := r.Runner.Run(ctx, task, req)
	if f := r.during[task.Name]; f != nil {
		delete(r.during, task.Name)
		f()
	}
	return resp, err
}

// The posting is fetched again, rewritten, while the model writes from its old text.
func TestR70APostingRewrittenDuringTheCall(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, section, during string
		told                  bool
	}{
		{"letter written again", "letter", "apply_letter", true},
		{"whole package", "", "apply_letter", true},
		{"control: rewritten before the call", "letter", "", true}, // CV and answers are older
		{"answers written again", "answers", "apply_answers", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, r, _ := r64bPackage(t)
			rr := &r70aRunner{Runner: r, during: map[string]func(){}}
			e.LLM = rr
			if c.during == "" {
				r70aRewrite(t, e, id)
			} else {
				rr.during[c.during] = func() { r70aRewrite(t, e, id) }
			}
			var v *View
			var err error
			if c.section == "" {
				v, err = e.Generate(ctx, id, "en", "", nil)
			} else {
				v, err = e.Regenerate(ctx, id, c.section, "", nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			part := map[string]int{"letter": partLetter, "answers": partAnswers, "": partCV | partLetter}[c.section]
			if want := c.during != ""; (v.PostingChanged&part == part) != want {
				t.Errorf("posting_changed = %b, want bits %b set = %v (notices %q)", v.PostingChanged, part, want, v.Notices)
			}
		})
	}
}

// An answer that the profile did not have for a moment never follows it again, once
// any edit of the package has stored the gap.
func TestR70AAnswerFollowsAfterAGap(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		edit  bool
		clear bool // the user empties the answer
		want  string
	}{
		{"letter edited meanwhile", true, false, "60.000 TL"},
		{"control: nothing edited", false, false, "60.000 TL"},
		{"control: emptied by the user", true, true, ""},
	} {
		e, id, _, p := r64bPackage(t)
		if c.clear {
			if _, err := e.SaveAnswers(ctx, id, []AnswerEdit{{Key: QSalary, Text: ""}}); err != nil {
				t.Fatal(err)
			}
		}
		p.Preferences.SalaryExpectation = ""
		if c.edit {
			if _, err := e.SaveLetter(ctx, id, "My own letter."); err != nil {
				t.Fatal(err)
			}
		}
		p.Preferences.SalaryExpectation = "60.000 TL"
		v, err := e.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if got := r64bAnswer(v, QSalary); got != c.want {
			t.Errorf("%s: pay in the package %q, want %q", c.name, got, c.want)
		}
	}
}

// The level of a language that the profile leaves open is unknown, not a gap; and of two
// languages in one entry each has its own level.
func TestR70AKeywordLanguageLevels(t *testing.T) {
	for _, c := range []struct {
		name, english, german, skill string
		gap                          bool
	}{
		{"no level in the profile", "", "A2", "Fluent English", false},
		{"no level in the profile, C1", "", "A2", "English (C1)", false},
		{"two languages, both levels reached", "C1", "A2", "Fluent English, basic German", false},
		{"native or fluent", "C1", "A2", "Native/fluent English", false},
		{"control: level reached", "C1", "A2", "Fluent English", false},
		{"control: level not reached", "A2", "A2", "Fluent English", true},
		{"control: language alone", "", "A2", "English", false},
		{"control: two languages, one too low", "A2", "A2", "Fluent English, basic German", true},
	} {
		p := r69aProfile(t)
		p.Languages[0].Level, p.Languages[1].Level = c.english, c.german
		if is := profile.Validate(p); profile.HasErrors(is) {
			t.Fatal(is)
		}
		j := model.Job{Title: "Nurse", SkillsRequired: []string{c.skill}}
		sel, bullets := LocalCV(p, j)
		k := Keywords(p, j, CVText(BuildCV(p, Application{Lang: "tr", Selection: sel, Bullets: bullets})))
		if len(k) != 1 || (k[0].Status == KWMissing) != c.gap {
			t.Errorf("%s: %+v, want missing = %v", c.name, k, c.gap)
		}
	}
}
