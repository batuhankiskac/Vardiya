package quality

import (
	"testing"
	"time"
)

func TestBughuntR29AFees(t *testing.T) {
	for text, want := range map[string]bool{
		"You pay nothing: we cover the training fee.":                  false,
		"We pay for your starter kit.":                                 false,
		"The company will pay for the starter kit.":                    false,
		"We pay the training fee.":                                     false,
		"The employer pays the training fee and you pay nothing.":      false,
		"You pay £30 for the training fee and we reimburse it.":        true,
		"You pay the training fee and we reimburse it.":                true,
		"You will pay for the training fee; we pay the rest.":          true,
		"We pay well, but a registration fee is due before you start.": true,
		"We pay weekly. A registration fee of £30 applies.":            true,
	} {
		f := Assess(Job{Title: "Job", Company: "Acme", URL: "https://a.b", Description: text}, time.Now())
		if got := len(f) > 0; got != want {
			t.Errorf("flagged %v, want %v: %s", got, want, text)
		}
	}
}
