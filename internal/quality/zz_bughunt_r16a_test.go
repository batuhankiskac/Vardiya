package quality

import (
	"testing"
	"time"
)

// Regression of QU-11.
func TestBughuntR16AFeeNamedNextToState(t *testing.T) {
	for _, d := range []string{
		"Devlet tarafından onaylı sertifika için eğitim ücreti ödenir.",
		"Eğitim ücreti İŞKUR tarafından karşılanmaz.",
		"Eğitim ücreti devlet tarafından karşılanmamaktadır.",
	} {
		ok := false
		for _, f := range Assess(Job{Title: "Satış Danışmanı", Company: "Acme", URL: "https://a.com/1", ApplyURL: "https://a.com/2", Description: d}, time.Now()) {
			ok = ok || f.Code == CodeSuspicious
		}
		if !ok {
			t.Errorf("not flagged: %s", d)
		}
	}
}
