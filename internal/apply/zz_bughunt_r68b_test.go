package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// "Missing keywords" says "Not in your profile" about languages and licences that are
// in it, although Insights finds the same skills there (fixed for Insights in round 55).
func TestR68BKeywordsKnowLanguagesAndLicences(t *testing.T) {
	p, err := profile.Parse(`
schema_version: 1
basics: {name: Elif Örnek, city: İzmir}
experience:
  - {company: Örnek Hastanesi, role: Hemşire, type: full_time, start: "2019", bullets: [{text: "Serviste vardiyalı çalıştı."}]}
skills:
  - name: Beceriler
    items: [{name: Microsoft Excel}, {name: İletişim}]
languages: [{language: İngilizce, level: B2}, {language: Almanca, level: A2}]
licences: [{name: Sürücü belgesi, class: B}]
`)
	if err != nil {
		t.Fatal(err)
	}
	profile.Normalize(p)
	n := insights.NewNormalizer(insights.ProfileGroups(p)...)
	have := insights.ProfileSkills(p, n)
	for _, c := range []struct {
		name, skill, lang string
		missing           bool
	}{
		{"English, in a CV that prints English (B2)", "English", "en", false},
		{"German for Almanca", "German", "tr", false},
		{"B sınıfı ehliyet", "B sınıfı ehliyet", "tr", false},
		{"İngilizce bilgisi", "İngilizce bilgisi", "tr", false},
		{"İleri düzey Excel", "İleri düzey Excel", "tr", false},
		{"İletişim becerileri", "İletişim becerileri", "tr", false},
		{"control: İngilizce", "İngilizce", "tr", false},
		{"control: MS Excel", "MS Excel", "tr", false},
		{"control: Sürücü belgesi", "Sürücü belgesi", "tr", false},
		{"control: another language is a gap", "French", "en", true},
		{"control: another class is a gap", "E sınıfı ehliyet", "tr", true},
		{"control: a real gap", "Phlebotomy", "en", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			found := true
			for _, k := range n.Canon(c.skill) {
				found = found && len(have[k.Key]) > 0
			}
			if found == c.missing {
				t.Fatalf("setup: Insights says in the profile = %v", found)
			}
			sel, bullets := LocalCV(p, model.Job{Title: "Hemşire", SkillsRequired: []string{c.skill}})
			cv := CVText(BuildCV(p, Application{Lang: c.lang, Selection: sel, Bullets: bullets}))
			k := Keywords(p, model.Job{Title: "Hemşire", SkillsRequired: []string{c.skill}}, cv)
			if len(k) != 1 || (k[0].Status == KWMissing) != c.missing {
				t.Errorf("%+v, want missing = %v; the CV:\n%s", k, c.missing, cv)
			}
			if c.skill == "English" && k[0].Status != KWShown { // the CV prints "English (B2)"
				t.Errorf("%+v, want shown; the CV:\n%s", k, cv)
			}
		})
	}
}
