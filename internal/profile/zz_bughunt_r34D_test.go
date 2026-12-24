package profile

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Facts shown to the user use the interface language; prompts keep one wording.
func TestBughuntR34DDisplayFacts(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	p := &Profile{Experience: []Experience{{ID: "exp.a", Role: "Intern", Company: "Acme", Type: "internship", Start: "2026-06"}},
		Education: []Education{{ID: "edu.a", School: "Acme University", Start: "2021", End: "2026", GPA: 3.1, GPAScale: 4}}}
	for lang, want := range map[string][2]string{
		"tr": {"Acme University, 2021–2026, GNO 3.1/4", "Intern @ Acme, 2026-06–devam, staj"},
		"en": {"Acme University, 2021–2026, GPA 3.1/4", "Intern @ Acme, 2026-06–present, internship"},
	} {
		i18n.SetCurrent(lang)
		if fs := DisplayFacts(p); fs[0].Text != want[0] || fs[1].Text != want[1] {
			t.Errorf("%s: %+v, want %q", lang, fs, want)
		}
		if fs := Facts(p); fs[1].Text != "Intern @ Acme, 2026-06–devam, staj" {
			t.Errorf("%s: the prompt text changed: %q", lang, fs[1].Text)
		}
	}
}
