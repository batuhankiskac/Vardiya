package autopilot

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var r68aSettings = Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true}

// Round 68, reviewer A. Only a condition of the posting kept the job out; the employer
// drops it, or the user corrects it. The inbox takes the job back, the funnel must too.
func TestR68AConditionGone(t *testing.T) {
	const title, head, cond = "Go Intern", "Go ve PostgreSQL ile backend stajı, ofiste. ", "Yalnızca 1. sınıf öğrencileri başvurabilir."
	job := func(text string) model.Job {
		return mkJob(title, "Acme", "İstanbul", model.EmploymentInternship, "software", text)
	}
	for _, c := range []struct {
		name   string
		change func(e *env)
		want   bool
	}{
		{"control: nothing changed", func(e *env) { e.seed("2026-12-17T06:30:00Z", job(head+cond)) }, false},
		{"control: other part edited", func(e *env) { e.seed("2026-12-17T06:30:00Z", job(head+cond+" Servis var.")) }, false},
		{"control: profile changed", func(e *env) {
			p := *e.prof
			p.Preferences.Cities = append(append([]string{}, p.Preferences.Cities...), "Ankara")
			e.prof = &p
			if err := e.st.SetUserField(ctx, e.ids[title], "class_years", ""); err != nil {
				e.t.Fatal(err)
			}
		}, true},
		{"employer dropped the condition", func(e *env) { e.seed("2026-12-17T06:30:00Z", job(head+"Bütün öğrenciler başvurabilir.")) }, true},
		{"user corrected the condition", func(e *env) {
			if err := e.st.SetUserField(ctx, e.ids[title], "class_years", ""); err != nil {
				e.t.Fatal(err)
			}
		}, true},
	} {
		e := newEnv(t)
		e.enable(r68aSettings)
		e.seed("2026-12-16T06:30:00Z", job(head+cond))
		e.mustRun("fetch")
		if err := e.st.ApplyExtraction(ctx, e.ids[title], store.Patch{Summary: "s", Requirements: model.Requirements{ClassYears: "1. sınıf"},
			Evidence: []model.Evidence{{Field: "class_years", Quote: cond}}}, "2026-12-16T09:00:00Z"); err != nil {
			t.Fatal(err)
		}
		e.mustRun("tick")
		if e.stage(title) != StageSkipped {
			t.Fatalf("%s: setup: %s", c.name, e.stage(title))
		}
		e.clock = e.clock.Add(24 * time.Hour)
		c.change(e)
		e.mustRun("fetch")
		if got := e.stage(title) != StageSkipped; got != c.want {
			t.Errorf("%s: back in the funnel = %v, want %v; sent %q", c.name, got, c.want, e.sent)
		}
	}
}

// The loop only runs the funnel when HasWork says so; after a profile change there is some.
func TestR68AHasWorkAfterProfileChange(t *testing.T) {
	for _, edit := range []bool{false, true} {
		e := newEnv(t)
		e.enable(r68aSettings)
		e.seed("2026-12-16T06:30:00Z", mkJob("Go Intern Ankara", "Eps", "Ankara", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste."))
		e.mustRun("fetch")
		if edit {
			p := *e.prof
			p.Preferences.Cities = append(append([]string{}, p.Preferences.Cities...), "Ankara")
			e.prof = &p
		}
		if got := e.run.HasWork(ctx); got != edit {
			t.Errorf("profile changed %v: HasWork = %v", edit, got)
		}
	}
}

// The line of the run: jobs looked at again are not among the "new" ones.
func TestR68ARunCounts(t *testing.T) {
	for _, edit := range []bool{false, true} {
		e := newEnv(t)
		e.enable(r68aSettings)
		mk := func(n string) model.Job {
			return mkJob("Go Intern "+n, n, "Ankara", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste.")
		}
		e.seed("2026-12-16T06:30:00Z", mk("A"), mk("B"), mk("C"))
		e.mustRun("fetch")
		if edit {
			p := *e.prof
			p.Preferences.Cities = append(append([]string{}, p.Preferences.Cities...), "Ankara")
			e.prof = &p
		}
		e.seed("2026-12-16T07:30:00Z", mkJob("Go Intern D", "D", "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile backend stajı, ofiste."))
		if rep := e.mustRun("fetch"); rep.Plausible+rep.Skipped > rep.NewJobs {
			t.Errorf("profile changed %v: %q", edit, rep.Summary())
		}
	}
}
