package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestR72ALevelOfALanguageBesideAnd(t *testing.T) {
	ko := profile.Language{ID: "ko", Language: "Korece", Level: "A2"}
	en := profile.Language{ID: "en", Language: "İngilizce", Level: "A2"}
	for _, c := range []struct {
		term string
		gap  bool
	}{
		{"Fluent written and spoken Korean", true}, {"Korean (written and spoken, fluent)", true}, {"Korean written and spoken C1", true},
		{"İleri düzeyde yazılı ve sözlü Korece", true}, {"C1 Korean, spoken and written", true},
		// controls
		{"Fluent written and spoken English", true}, {"English (written and spoken, fluent)", true}, {"Korean C1", true}, {"Fluent Korean", true},
		{"Korean", false}, {"Written and spoken Korean", false}, {"Korean A2", false}, {"English and Korean", false},
	} {
		if got := r71aStatus(c.term, en, ko); (got == KWMissing) != c.gap {
			t.Errorf("%q: %s, want gap %v", c.term, got, c.gap)
		}
	}
}
