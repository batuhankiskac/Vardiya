// file: internal/quality/zz_bughunt_r52a_test.go
package quality

import "testing"

func TestR52LuresAndHonestLines(t *testing.T) {
	for text, want := range map[string]bool{
		"Get rich in 30 days!":                                             true,  // control
		"Earn £300 per day from home!":                                     true,  // control
		"Earn £14.50 per hour driving patients from home to hospital.":     false, // control
		"You will get rich support from our team.":                         false, // control
		"Earn £14.50 per hour driving patients from home to dialysis.":     false,
		"Earn £14.50 per hour taking residents from home to day services.": false,
		"Get rich working from home!":                                      true,
		"Get rich with crypto trading!":                                    true,
		"Get rich, quit your job!":                                         true,
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}
