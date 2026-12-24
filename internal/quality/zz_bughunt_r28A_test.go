package quality

import (
	"testing"
	"time"
)

func TestBughuntR28AFees(t *testing.T) {
	for text, want := range map[string]bool{
		"Eğitim ücreti tarafınıza aittir.":                        true, // yours, not ours
		"Eğitim ücreti tarafımıza aittir.":                        false,
		"Eğitim ücreti firmamıza aittir.":                         false,
		"Pay $99 for your starter kit.":                           true,
		"A $50 deposit for the starter kit is needed.":            true,
		"You will receive a starter kit; no payment is required.": false,
		"No fee for the starter kit.":                             false,
		"You pay the training fee and we reimburse it.":           true,
		"We cover the training fee.":                              false,
	} {
		f := Assess(Job{Title: "Job", Company: "Acme", URL: "https://a.b", Description: text}, time.Now())
		if got := len(f) > 0; got != want {
			t.Errorf("flagged %v, want %v: %s", got, want, text)
		}
	}
}
