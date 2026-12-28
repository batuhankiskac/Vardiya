package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Of languages joined by "or" one is enough, also when the filter does not know the other.
func TestR71SpeaksAtOneOfTwo(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{ID: "en", Language: "İngilizce", Level: "C1"}, {ID: "ko", Language: "Korece", Level: "A1"}}}
	for term, want := range map[string]bool{
		"English or Korean C1":     true,
		"English C1 and Korean C1": false,
		"English C1 and Korean A1": true,
	} {
		if got := SpeaksAt(p, term); got != want {
			t.Errorf("%q: %v, want %v", term, got, want)
		}
	}
}
