package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The level behind "and" is that of something else. Right at 979f7f0.
func TestR73AOneLanguageAndAnotherSkill(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "Polish", Level: "A2"}, {Language: "English", Level: "C1"}}}
	for _, c := range []struct {
		term string
		want bool
	}{
		{"Basic Polish and good communication skills", true},
		{"Basic Polish and advanced Excel", true},
		{"Temel Lehçe ve ileri Excel", true},
		// controls
		{"Basic Polish", true},
		{"Fluent written and spoken Polish", false},
		{"Fluent Polish and basic Excel", false},
		{"Fluent English and basic Polish", true},
	} {
		if got := SpeaksAt(p, c.term); got != c.want {
			t.Errorf("%q: %v, want %v", c.term, got, c.want)
		}
	}
}
