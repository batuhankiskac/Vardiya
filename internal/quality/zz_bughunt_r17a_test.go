package quality

import (
	"testing"
	"time"
)

// Regression of QU-12: the participle is missing from the endings.
func TestBughuntR17AFeePaidByState(t *testing.T) {
	for _, d := range []string{
		"Eğitim ücreti İŞKUR tarafından karşılanan bir programdır.",
		"Eğitim ücreti devlet tarafından ödenen kurs.",
	} {
		for _, f := range Assess(Job{Title: "Kursiyer", Company: "Acme", URL: "https://a.com/1", ApplyURL: "https://a.com/2", Description: d}, time.Now()) {
			if f.Code == CodeSuspicious {
				t.Errorf("flagged: %s: %s", d, f.Detail)
			}
		}
	}
}
