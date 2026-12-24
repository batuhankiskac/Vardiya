package apply

import (
	"strings"
	"testing"
)

// An employer with a Turkish suffix is checked at the start of a sentence too.
func TestBughuntR36BInventedEmployerStartsSentence(t *testing.T) {
	p := r34Profile("Kasiyer", "İşletme", "Kasa", "Ege Üniversitesi", "Günde 200 müşteriye hizmet verdi.")
	p.Experience[0].Company = "Migros"
	lx, c := NewLexicon(p), corpusFor(p, []string{"exp.a", "exp.a.b1"}, nil)
	for text, name := range map[string]string{
		"Amazon'da müşterilere hizmet verdim.":                     "Amazon",
		"Kasada çalıştım. Trendyol’un müşterilerine destek oldum.": "Trendyol",
	} {
		if fl := Check(lx, text, c); !strings.Contains(kinds(fl), name) {
			t.Errorf("%q: %s must be flagged, got %q", text, name, kinds(fl))
		}
	}
	for _, text := range []string{
		"Migros'ta müşterilere hizmet verdim.",
		"Türkiye'de müşterilere hizmet verdim.",
		"Müşterilere hizmet verdim.",
		"It's a pleasure to serve customers.",
		"We've served customers.",
		"I'd like to serve customers. Don't hesitate to call.",
		"They're customers. You'll see. I'm ready.",
	} {
		if fl := Check(lx, text, c); len(fl) > 0 {
			t.Errorf("%q: no flag expected, got %q", text, kinds(fl))
		}
	}
}
