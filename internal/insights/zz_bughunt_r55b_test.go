// file: internal/insights/zz_bughunt_r55b_test.go
package insights

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r55bMissing returns, by posting skill, whether the skills tab lists it under
// "skills you don't have".
func r55bMissing(p *profile.Profile, skill string) bool {
	profile.Normalize(p)
	n := NewNormalizer(ProfileGroups(p)...)
	rows := []store.InsightRow{{ID: 1, FirstSeenAt: "2026-12-20T09:00:00Z", SkillsRequired: []string{skill}}}
	return len(Demand(rows, n, ProfileSkills(p, n), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)).Missing) > 0
}

// The extraction prompt asks for languages as skills; the profile keeps them in
// their own section.
func TestR55BProfileLanguageIsNotMissing(t *testing.T) {
	for _, c := range []struct {
		lang, skill string
		missing     bool
	}{
		{"İngilizce", "Excel", false},  // control: from the skills section
		{"İngilizce", "Almanca", true}, // control: a language the user does not have
		{"İngilizce", "İngilizce", false},
		{"İngilizce", "English", false},
		{"English", "İngilizce bilgisi", false},
		{"English", "English", false},
	} {
		p := profile.New()
		p.Skills = []profile.SkillGroup{{Name: "Ofis", Items: []profile.Skill{{Name: "Excel"}}}}
		p.Languages = []profile.Language{{Language: c.lang, Level: "C1"}}
		if got := r55bMissing(p, c.skill); got != c.missing {
			t.Errorf("profile language %q, posting skill %q: missing = %v, want %v", c.lang, c.skill, got, c.missing)
		}
	}
}

func TestR55BProfileCertificateIsNotMissing(t *testing.T) {
	for _, c := range []struct {
		cert, skill string
		missing     bool
	}{
		{"HACCP", "Forklift", true}, // control
		{"HACCP", "HACCP", false},
		{"İlk Yardım", "First Aid", false},
		{"PMP", "PMP", false},
	} {
		p := profile.New()
		p.Certifications = []profile.Certification{{Name: c.cert}}
		if got := r55bMissing(p, c.skill); got != c.missing {
			t.Errorf("certificate %q, posting skill %q: missing = %v, want %v", c.cert, c.skill, got, c.missing)
		}
	}
	// Control: the same words as a licence are found.
	p := profile.New()
	p.Licences = []profile.Licence{{Name: "HACCP"}}
	if r55bMissing(p, "HACCP") {
		t.Error("control: licence HACCP is missing")
	}
}

func TestR55BLicenceWithSeveralClasses(t *testing.T) {
	for _, c := range []struct {
		class, skill string
		missing      bool
	}{
		{"B", "B sınıfı ehliyet", false},     // control
		{"C", "C sınıfı ehliyet", false},     // control
		{"A2, B", "B sınıfı ehliyet", false}, // control
		{"B, C", "D sınıfı ehliyet", true},   // control
		{"B, C", "B sınıfı ehliyet", false},
		{"B, C, CE", "C sınıfı ehliyet", false},
		{"B ve C", "C sınıfı ehliyet", false},
		{"B/C", "B sınıfı ehliyet", false},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{Name: "Sürücü belgesi", Class: c.class}}
		if got := r55bMissing(p, c.skill); got != c.missing {
			t.Errorf("licence class %q, posting skill %q: missing = %v, want %v", c.class, c.skill, got, c.missing)
		}
	}
}

func TestR55BPluralSkillEnding(t *testing.T) {
	for _, c := range []struct {
		skill   string
		missing bool
	}{
		{"İletişim", false},            // control
		{"İletişim becerisi", false},   // control
		{"Communication skills", true}, // control: another word
		{"Müzakere becerileri", true},  // control: another skill
		{"İletişim becerileri", false},
	} {
		p := profile.New()
		p.Skills = []profile.SkillGroup{{Items: []profile.Skill{{Name: "İletişim"}}}}
		if got := r55bMissing(p, c.skill); got != c.missing {
			t.Errorf("profile skill İletişim, posting skill %q: missing = %v, want %v", c.skill, got, c.missing)
		}
	}
	n := NewNormalizer()
	rows := []store.InsightRow{{ID: 1, SkillsRequired: []string{"İletişim becerisi"}}, {ID: 2, SkillsRequired: []string{"İletişim becerileri"}}}
	if s := Demand(rows, n, nil, time.Now()).Skills; len(s) != 1 || s[0].Count != 2 {
		t.Errorf("one skill in two postings is counted as %+v", s)
	}
}

type r55bRunner struct{ prompt string }

func (r *r55bRunner) Run(_ context.Context, _ llm.Task, req llm.Request) (llm.Response, error) {
	r.prompt = req.System + "\n" + req.User
	return llm.Response{JSON: json.RawMessage(`{"summary_tr":"s","weeks":[{"goal_tr":"g","tasks_tr":["t"],"resources":[]},{"goal_tr":"g","tasks_tr":["t"],"resources":[]}],"project":{"title_tr":"t","description_tr":"d","deliverables_tr":[],"fact_hint_tr":""}}`)}, nil
}

func TestR55BPlanLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.TR) })
	for _, c := range []struct{ ui, want, not string }{
		{i18n.TR, "in Turkish", "in English"}, // control
		{i18n.EN, "in English", "fields in Turkish"},
	} {
		i18n.SetCurrent(c.ui)
		r := &r55bRunner{}
		if _, err := newEngine(t, r).GeneratePlan(context.Background(), "Excel", 3, nil, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.prompt, c.want) || strings.Contains(r.prompt, c.not) {
			t.Errorf("UI %s: the plan prompt does not ask for text %q (asks for Turkish: %v)", c.ui, c.want, strings.Contains(r.prompt, "fields in Turkish"))
		}
	}
}

// Postings name the car licence in other words than the profile.
func TestR55BLicenceInOtherWords(t *testing.T) {
	for _, c := range []struct {
		name, class, skill string
		missing            bool
	}{
		{"Sürücü belgesi", "B", "B sınıfı ehliyet", false}, // control
		{"Sürücü belgesi", "B", "Driver's License", false}, // control
		{"Sürücü belgesi", "B", "D sınıfı ehliyet", true},  // control
		{"Sürücü belgesi", "A2", "Driving licence", true},  // control: a motorcycle
		{"Sürücü belgesi", "B", "Ehliyet", false},
		{"Sürücü belgesi", "B", "Driving licence", false},
		{"Driving licence", "B", "Driving license", false},
		{"Driving licence", "B", "Sürücü belgesi", false},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{Name: c.name, Class: c.class}}
		if got := r55bMissing(p, c.skill); got != c.missing {
			t.Errorf("licence %q class %q, posting skill %q: missing = %v, want %v", c.name, c.class, c.skill, got, c.missing)
		}
	}
}
