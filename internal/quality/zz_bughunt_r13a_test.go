package quality

import "testing"

func TestBughuntR13AFeePaidThenOtherFeeDenied(t *testing.T) {
	for d, want := range map[string]bool{
		"Kayıt ücreti başvuru sırasında ödenir, eğitim ücreti alınmaz.": true,
		"Kayıt ücreti nakit ödenir, dosya masrafı yoktur.":              true,
		"Eğitim ücreti peşin ödenir, kayıt ücreti talep edilmez.":       true,
		"Kayıt ücreti aday tarafından ödenir, eğitim ücreti alınmaz.":   true,
	} {
		if _, ok := suspicious(Job{Company: "Acme", Title: "Danışman", Description: d}); ok != want {
			t.Errorf("flagged %v want %v: %s", ok, want, d)
		}
	}
}
