package quality

import "testing"

// The candidate pays the course; the company pays something else.
func TestBughuntR11AFeeHiddenByNextItem(t *testing.T) {
	for _, d := range []string{
		"Eğitim ücreti aday tarafından ödenir, yol masrafı firmamızca karşılanır.",
		"Kayıt ücreti adaylar tarafından ödenir, yemek ücreti şirketimiz tarafından karşılanır.",
	} {
		if _, ok := suspicious(Job{Company: "Acme", Title: "Danışman", Description: d}); !ok {
			t.Errorf("not flagged: %s", d)
		}
	}
}
