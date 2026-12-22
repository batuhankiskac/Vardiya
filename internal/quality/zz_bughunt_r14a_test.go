package quality

import "testing"

func TestBughuntR14AFees(t *testing.T) {
	for d, want := range map[string]bool{
		"Eğitim ücreti şirket tarafından ödenir, kayıt ücreti alınmaz.":    false,
		"Eğitim ücreti firmamızca ödenir, dosya masrafı yoktur.":           false,
		"Eğitim ücreti tarafımızca ödenir, kayıt ücreti talep edilmez.":    false,
		"Kayıt ücreti, eğitim ücreti alınmaz.":                             false,
		"Eğitim ücreti ödenir, kayıt ücreti şirket tarafından karşılanır.": false,
		"Eğitim ücreti çalışana ödenir, kayıt ücreti alınmaz.":             false,
		"Eğitim ücreti İŞKUR tarafından ödenir, kayıt ücreti alınmaz.":     false,
		"Eğitim ücreti devlet tarafından ödenir, adaydan ücret alınmaz.":   false,
	} {
		if f, ok := suspicious(Job{Company: "Acme", Title: "Danışman", Description: d}); ok != want {
			t.Errorf("flagged %v want %v: %s %v", ok, want, d, f)
		}
	}
}
