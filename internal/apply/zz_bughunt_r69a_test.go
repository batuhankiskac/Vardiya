package apply

import (
	"context"
	"os/exec"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r69aProfile(t *testing.T) *profile.Profile {
	t.Helper()
	p, err := profile.Parse(`
schema_version: 1
basics: {name: Elif Örnek, city: İzmir, email: elif@example.com}
experience:
  - {company: Örnek Hastanesi, role: Hemşire, type: full_time, start: "2019", bullets: [{text: "Serviste vardiyalı çalıştı."}]}
skills:
  - name: Beceriler
    items: [{name: Python}, {name: SAP MM}, {name: MS Office}, {name: İletişim}, {name: Excel}]
languages: [{language: İngilizce, level: A2}, {language: Almanca, level: C1}]
licences: [{name: Sürücü belgesi, class: B}]
`)
	if err != nil {
		t.Fatal(err)
	}
	profile.Normalize(p)
	return p
}

// "Visible in the CV" for a level, a tool or a module that the profile does not have.
func TestR69AKeywordsClaimTooMuch(t *testing.T) {
	p := r69aProfile(t)
	for _, c := range []struct {
		name, skill, lang string
		gap               bool // must not be said to be in the profile
	}{
		{"English A2, C1 asked", "C1 English", "en", true},
		{"English A2, fluent asked", "Fluent English", "en", true},
		{"English A2, ileri derecede asked", "İleri derecede İngilizce", "tr", true},
		{"English A2, C1 in brackets", "İngilizce (C1)", "tr", true},
		{"tools in brackets", "Python (Django, Flask)", "en", true},
		{"another module of SAP", "SAP FI", "tr", true},
		{"control: the language alone", "English", "en", false},
		{"control: the level is reached", "B2 German", "en", false},
		{"control: the same level", "Almanca (C1)", "tr", false},
		{"control: ileri düzey Excel", "İleri düzey Excel", "tr", false},
		{"control: the module itself", "SAP MM", "tr", false},
		{"control: B sınıfı ehliyet", "B sınıfı ehliyet", "tr", false},
		{"control: İletişim becerileri", "İletişim becerileri", "tr", false},
		{"control: a real gap", "Phlebotomy", "en", true},
	} {
		j := model.Job{Title: "Hemşire", SkillsRequired: []string{c.skill}}
		sel, bullets := LocalCV(p, j)
		k := Keywords(p, j, CVText(BuildCV(p, Application{Lang: c.lang, Selection: sel, Bullets: bullets})))
		if len(k) != 1 || (k[0].Status == KWMissing) != c.gap {
			t.Errorf("%s: %+v, want missing = %v", c.name, k, c.gap)
		}
	}
}

// The check that reads the PDF back looks for the words of the posting, and a term is
// "shown" since round 68 when the CV has it under another name.
func TestR69AReadabilityOfAKnownSkill(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst binary not installed")
	}
	ctx := context.Background()
	for _, c := range []struct{ name, skill, lang string }{
		{"English in a Turkish CV", "English", "tr"},
		{"B sınıfı ehliyet in a Turkish CV", "B sınıfı ehliyet", "tr"},
		{"İngilizce bilgisi", "İngilizce bilgisi", "tr"},
		{"control: İngilizce", "İngilizce", "tr"},
		{"control: Excel", "Excel", "tr"},
		{"control: Sürücü belgesi", "Sürücü belgesi", "tr"},
		{"control: a gap is not looked for", "Phlebotomy", "tr"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, jobID := newEngine(t, okRunner())
			p := r69aProfile(t)
			e.Profile = func() (*profile.Profile, error) { return p, nil }
			if err := e.Store.ApplyExtraction(ctx, jobID, store.Patch{Summary: "s", SkillsRequired: []string{c.skill}}, "2026-12-16T11:00:00Z"); err != nil {
				t.Fatal(err)
			}
			if _, err := e.GenerateLocal(ctx, jobID, c.lang, ""); err != nil {
				t.Fatal(err)
			}
			rep, err := e.CheckATS(ctx, jobID)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range rep.Checks {
				if k.Name == i18n.L("apply.ats.skills") && !k.OK {
					t.Errorf("the CV is readable, the report says it lost %q", k.Detail)
				}
			}
		})
	}
}

func BenchmarkR69AKeywords(b *testing.B) {
	p, _ := profile.Parse("schema_version: 1\nbasics: {name: A}\nskills: [{name: S, items: [{name: Go}, {name: SQL}]}]")
	profile.Normalize(p)
	j := model.Job{SkillsRequired: []string{"A1", "B1x", "English", "Rust", "Java", "Kotlin"}}
	for b.Loop() {
		Keywords(p, j, "Go SQL")
	}
}
