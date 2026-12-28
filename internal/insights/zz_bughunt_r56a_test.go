package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r56aMissing(p *profile.Profile, skill string) bool {
	profile.Normalize(p)
	n := NewNormalizer(ProfileGroups(p)...)
	rows := []store.InsightRow{{ID: 1, FirstSeenAt: "2026-12-20T09:00:00Z", SkillsRequired: []string{skill}}}
	return len(Demand(rows, n, ProfileSkills(p, n), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)).Missing) > 0
}

// Only a licence for the road proves "Ehliyet".
func TestR56AMachineLicenceIsNoDrivingLicence(t *testing.T) {
	for _, c := range []struct {
		name, class, skill string
		missing            bool
	}{
		{"Sürücü belgesi", "B", "Ehliyet", false},                 // control
		{"B sınıfı ehliyet", "", "Sürücü belgesi", false},         // control
		{"Forklift ehliyeti", "", "Ehliyet", true},                // control
		{"Sürücü belgesi", "A2", "Ehliyet", true},                 // control
		{"Ekskavatör ehliyeti", "", "Ekskavatör ehliyeti", false}, // control
		{"Ekskavatör ehliyeti", "", "Ehliyet", true},
		{"Kepçe ehliyeti", "", "Sürücü belgesi", true},
		{"İHA ehliyeti", "", "Ehliyet", true},
		{"A2 sınıfı ehliyet", "", "Ehliyet", true},
		{"Provisional driving licence", "", "Driving licence", true},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{{Name: c.name, Class: c.class}}
		if got := r56aMissing(p, c.skill); got != c.missing {
			t.Errorf("licence %q class %q, posting skill %q: missing = %v, want %v", c.name, c.class, c.skill, got, c.missing)
		}
	}
}

func TestR56AProfileLanguageWithLevelInThePosting(t *testing.T) {
	for _, c := range []struct {
		lang, skill string
		missing     bool
	}{
		{"English", "İngilizce", false},        // control
		{"English", "Advanced English", false}, // control
		{"English", "İngilizce (B2)", false},   // control
		{"English", "Fluent German", true},     // control
		{"English", "Fluent English", false},
		{"İngilizce", "İyi derecede İngilizce", false},
		{"İngilizce", "English language skills", false},
		{"Romence", "Romanian", false},
		{"Bulgarca", "Bulgarian", false},
		{"İsveççe", "Swedish", false},
	} {
		p := profile.New()
		p.Languages = []profile.Language{{Language: c.lang, Level: "C2"}}
		if got := r56aMissing(p, c.skill); got != c.missing {
			t.Errorf("profile language %q, posting skill %q: missing = %v, want %v", c.lang, c.skill, got, c.missing)
		}
	}
}
