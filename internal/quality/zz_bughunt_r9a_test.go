package quality

import "testing"

func TestBughuntR9ARealFeeHidden(t *testing.T) {
	for _, d := range []string{
		"Kayıt ücreti alınır, firma yemek masraflarını karşılar.",
		"Eğitim ücreti alınır, kayıt ücreti yoktur.",
		"Depozito gereklidir, kargo ücreti yok.",
		"We do not ask for experience, but a training fee is required.",
	} {
		if _, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); !ok {
			t.Errorf("not flagged: %s", d)
		}
	}
}

func TestBughuntR9ASalaryAccountFlagged(t *testing.T) {
	for _, d := range []string{
		"Maaşlar banka hesabına ödenir, eğitim ücreti şirketimiz tarafından karşılanır.",
	} {
		if f, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); ok {
			t.Errorf("flagged: %s\n\t%v", d, f)
		}
	}
}
