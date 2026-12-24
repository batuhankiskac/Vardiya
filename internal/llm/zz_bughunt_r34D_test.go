package llm

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// No provider name or note stays Turkish in the English interface.
func TestBughuntR34DPresetNames(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent("en")
	for _, p := range LocalizedPresets() {
		if s := strings.ToLower(p.Name + " " + p.Note); strings.ContainsAny(s, "ığşçöü") || strings.Contains(s, "uyumlu") {
			t.Errorf("%s: %q %q", p.ID, p.Name, p.Note)
		}
	}
	i18n.SetCurrent("tr")
	for i, p := range LocalizedPresets() {
		if p.Name != Presets[i].Name {
			t.Errorf("%s: Turkish name %q, want %q", p.ID, p.Name, Presets[i].Name)
		}
	}
}
