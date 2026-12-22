package quality

import "testing"

func TestBughuntR15APublicBodyPays(t *testing.T) {
	for _, d := range []string{
		"Eğitim ücreti İŞKUR tarafından karşılanır.",
		"Eğitim ücreti İŞKUR tarafından ödenir.",
		"Eğitim ücreti devlet tarafından karşılanmaktadır.",
	} {
		if f, ok := suspicious(Job{Company: "Acme", Title: "Danışman", Description: d}); ok {
			t.Errorf("flagged: %s %v", d, f)
		}
	}
}
