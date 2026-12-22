package quality

import "testing"

func TestBughuntR10AFeeNotNeeded(t *testing.T) {
	for _, d := range []string{
		"Eğitim ücreti gerekli değildir, şirketimiz karşılar.",
		"Eğitim ücreti ödenir, şirketimiz karşılar.",
		"Kayıt ücreti zorunlu değildir, eğitim ücreti alınmaz.",
	} {
		if f, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); ok {
			t.Errorf("flagged: %s\n\t%s", d, f.Detail)
		}
	}
}
