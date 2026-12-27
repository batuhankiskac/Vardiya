package profile

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

func TestR46YAMLErrorsAreTranslated(t *testing.T) {
	before := i18n.Current()
	defer i18n.SetCurrent(before)
	i18n.SetCurrent("tr")
	for text, want := range map[string]string{
		"hobbies: [a]\n":                         `satır 1: bilinmeyen alan "hobbies"`,
		"basics:\n  name: [a]\n":                 "satır 2: bu alana",
		"basics:\n  name: A\nbasics:\n  name: B": "satır 3: ",
		"basics:\n  name: \"A\n":                 "YAML yazımı hatalı",
	} {
		_, err := Parse(text)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "yaml:") {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}
