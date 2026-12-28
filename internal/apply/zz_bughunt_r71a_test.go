package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r71aStatus(term string, langs ...profile.Language) string {
	k := Keywords(&profile.Profile{Languages: langs}, model.Job{SkillsRequired: []string{term}}, "")
	return k[0].Status
}

// Round 71, reviewer A. match.SpeaksAt reads a term with a language of the filter's table by
// the filter alone, which passes over all other languages: their level is not compared.
func TestR71AKeywordLevelBesideAKnownLanguage(t *testing.T) {
	en := profile.Language{ID: "en", Language: "İngilizce", Level: "C1"}
	ko := profile.Language{ID: "ko", Language: "Korece", Level: "A1"}
	ko2 := profile.Language{ID: "ko", Language: "Korece", Level: "C1"}
	de := profile.Language{ID: "de", Language: "Almanca", Level: "A1"}
	for _, c := range []struct {
		term  string
		langs []profile.Language
		gap   bool
	}{
		{"English C1 and Korean C1", []profile.Language{en, ko}, true},
		{"Fluent English, fluent Korean", []profile.Language{en, ko}, true},
		{"İngilizce C1, Korece C1", []profile.Language{en, ko}, true},
		{"Korean C1", []profile.Language{en, ko}, true},                  // control
		{"English C1 and German C1", []profile.Language{en, de}, true},   // control
		{"English C1 and Korean C1", []profile.Language{en, ko2}, false}, // control
		{"English and Korean", []profile.Language{en, ko}, false},        // control
		{"English C1 and Korean A1", []profile.Language{en, ko}, false},  // control
		{"English C1", []profile.Language{en, ko}, false},                // control
	} {
		if got := r71aStatus(c.term, c.langs...); (got == KWMissing) != c.gap {
			t.Errorf("%q with %v: %s, want a gap = %v", c.term, c.langs, got, c.gap)
		}
	}
}

// The further names of a language are known to the letter check, but not to the keywords.
func TestR71AKeywordOtherNameOfALanguage(t *testing.T) {
	for _, c := range []struct{ has, term string }{
		{"Çince", "Mandarin"}, {"Farsça", "Farsi"}, {"Azerice", "Azerbaycanca"}, {"Felemenkçe", "Flamanca"},
		{"Felemenkçe", "Hollandaca"}, {"Hollandaca", "Dutch"}, {"Çince", "Chinese"}, {"Farsça", "Persian"}, // controls
	} {
		if got := r71aStatus(c.term, profile.Language{ID: "x", Language: c.has, Level: "C1"}); got == KWMissing {
			t.Errorf("profile %s, posting %s: reported as a gap", c.has, c.term)
		}
	}
}
