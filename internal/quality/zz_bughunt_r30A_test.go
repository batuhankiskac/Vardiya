package quality

import (
	"testing"
	"time"
)

// What else the employer pays does not make the fee free.
func TestBughuntR30AFees(t *testing.T) {
	for text, want := range map[string]bool{
		"The company will pay all salaries on time, but candidates must pay a registration fee.": true,
		"We pay your travel; the registration fee of £30 is yours to pay.":                       true,
		"The employer pays the first week's wages after your training fee has arrived.":          true,
		"We cover travel but a registration fee of £30 is due.":                                  true,
		"You pay a deposit of £100 for the starter kit.":                                         true,
		"You pay only £20 for your starter kit.":                                                 true,
		"We cover travel, uniform and training fee.":                                             false,
		"We cover the full cost of your training fee.":                                           false,
		"We'll also cover your application fee.":                                                 false,
		"Our company will pay for the training fee, uniform and lunch.":                          false,
		"The training fee is £200 and we will reimburse it after three months.":                  false,
		"We pay the registration fee once you pass probation.":                                   false,
	} {
		f := Assess(Job{Title: "Job", Company: "Acme", URL: "https://a.b", Description: text}, time.Now())
		if got := len(f) > 0; got != want {
			t.Errorf("flagged %v, want %v: %s", got, want, text)
		}
	}
}
