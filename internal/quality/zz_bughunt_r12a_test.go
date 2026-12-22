package quality

import "testing"

func TestBughuntR12AFee(t *testing.T) {
	for d, want := range map[string]bool{
		"Eğitim ücreti ödenir, yol ücreti şirketimiz tarafından karşılanır.":  false,
		"Eğitim ücreti ve yemek ödenir, servis ücreti firmamızca karşılanır.": false,
		"Eğitim ücreti şirketimizce ödenir, yemek ücreti karşılanır.":         false,
		"Kayıt ücreti adaydan alınır, yol masrafı firmamızca karşılanır.":     true,
	} {
		if _, ok := suspicious(Job{Company: "Acme", Title: "Danışman", Description: d}); ok != want {
			t.Errorf("flagged %v want %v: %s", ok, want, d)
		}
	}
}
