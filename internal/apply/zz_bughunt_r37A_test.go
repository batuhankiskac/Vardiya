package apply

import (
	"strings"
	"testing"
)

// The Turkish suffix behind a name ("Bilkent'ten") was read as the English
// number ten, an error nobody can fix in the text.
func TestBughuntR37ASuffixIsNoNumber(t *testing.T) {
	p := r34Profile("Kasiyer", "İşletme", "Kasa", "Bilkent Üniversitesi", "Günde 200 müşteriye hizmet verdi.")
	p.Experience[0].Company = "Siemens"
	lx, c := NewLexicon(p), corpusFor(p, []string{"exp.a", "exp.a.b1", "edu.a"}, []string{"Bilkent Üniversitesi"})
	for _, text := range []string{
		"Bilkent'ten mezun oldum.",
		"Siemens’ten ayrıldıktan sonra kendimi geliştirdim.",
	} {
		if got := kinds(Check(lx, text, c)); strings.Contains(got, "number") {
			t.Errorf("%q: %s", text, got)
		}
	}
	for _, text := range []string{
		"I managed ten stores.",
		"I managed Siemens' ten stores.",
		"I managed Siemens's ten stores.",
		"Siemens'te on iki mağaza yönettim.",
	} {
		if got := kinds(Check(lx, text, c)); !strings.Contains(got, "number") {
			t.Errorf("%q: the invented number must be flagged, got %q", text, got)
		}
	}
}
