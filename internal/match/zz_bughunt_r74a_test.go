package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 74, reviewer A. A term that gives a language without a level and another skill with
// one: the level is still taken for that of the language when the filter knows the language,
// or when "written" or "spoken" stands in the term (R73A-8 is half fixed).
func TestR74ASpokenLanguageAndAnotherSkill(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "Polish", Level: "A2"}, {Language: "English", Level: "B1"}}}
	for _, c := range []struct {
		term string
		want bool
	}{
		{"English and advanced Excel", true},
		{"Spoken English and advanced Excel", true},
		{"Written and spoken Polish and advanced Excel", true},
		{"Yazılı ve sözlü İngilizce, ileri düzey Excel", true},
		// controls
		{"Intermediate English and advanced Excel", true},
		{"Orta düzey İngilizce ve ileri Excel", true},
		{"Polish and advanced Excel", true},
		{"Basic Polish and advanced Excel", true},
		{"Fluent English and basic Excel", false},
		{"Fluent written and spoken English", false},
		{"Fluent written and spoken Polish", false},
		{"Written and spoken English, fluent", false},
	} {
		if got := SpeaksAt(p, c.term); got != c.want {
			t.Errorf("%q: %v, want %v", c.term, got, c.want)
		}
	}
}
