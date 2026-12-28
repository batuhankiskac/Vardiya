package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 75, reviewer A. A level behind a comma belongs to the language although a word
// stands beside it that besideLevel does not list ("speaker", "konuşabilen"). ofOtherSkill
// takes it for another skill, and the CV check says a B1 speaker is fluent.
func TestR75ALevelBehindAComma(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "English", Level: "B1"}}}
	for _, c := range []struct {
		term string
		want bool
	}{
		{"English, native speaker", false},
		{"English, fluent speaker", false},
		{"English, fluent communication", false},
		{"English, B2 certificate", false},
		{"İngilizce, akıcı konuşabilen", false},
		{"İngilizce, ileri derecede hakim", false},
		{"İngilizce, en az B2 düzeyinde bilen", false},
		// controls
		{"English (native speaker)", false},
		{"English, fluent", false},
		{"İngilizce, ileri seviye", false},
		{"English and advanced Excel", true},
		{"English & advanced MS Office", true},
		{"Yazılı ve sözlü İngilizce, ileri düzey Excel", true},
		{"Fluent English and basic Excel", false},
	} {
		if got := SpeaksAt(p, c.term); got != c.want {
			t.Errorf("%q: %v, want %v", c.term, got, c.want)
		}
	}
}
