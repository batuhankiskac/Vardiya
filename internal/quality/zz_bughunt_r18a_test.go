package quality

import "testing"

// Regression of QU-13: what the state pays is not the fee.
func TestBughuntR18AStatePaysSomethingElse(t *testing.T) {
	for _, s := range []string{
		"İŞKUR tarafından ödenen günlük harçlık için kayıt ücreti 500 TL alınır.",
		"Devlet tarafından ödenen destekten yararlanmak için 750 TL kayıt ücreti gereklidir.",
		"Bakanlık tarafından karşılanan kısım dışında eğitim ücreti 1000 TL alınır.",
	} {
		if _, ok := suspicious(Job{Company: "Acme", Title: "Stajyer", Description: s}); !ok {
			t.Errorf("no warning: %s", s)
		}
	}
}
