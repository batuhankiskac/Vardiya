// file: internal/quality/zz_bughunt_r51a_test.go
package quality

import "testing"

func TestR51LuresAndHonestLines(t *testing.T) {
	for text, want := range map[string]bool{
		// controls
		"Earn £300 per day from home!":                                 true,
		"Earn £14.50 per hour driving patients from home to hospital.": false,
		"Get rich in 30 days!":                                         true,
		"You will get rich experience in patient care.":                false,
		// working from home "to ..." is still the lure
		"Earn $500 a day working from home to support your family!": true,
		"Earn £300 per day from home to boost your income!":         true,
		// "rich" with another noun
		"You will get rich support from our team.":             false,
		"You get rich and varied work.":                        false,
		"Get rich clinical, teaching and research experience.": false,
		"You get rich professional development.":               false,
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}
