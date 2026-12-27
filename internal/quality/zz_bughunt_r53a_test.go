// file: internal/quality/zz_bughunt_r53a_test.go
package quality

import "testing"

func r53Check(t *testing.T, rows map[string]bool) {
	t.Helper()
	for text, want := range rows {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}

// "rich" before a noun is no promise of wealth.
func TestR53RichBeforeANoun(t *testing.T) {
	r53Check(t, map[string]bool{
		"Get rich quick!": true, // control
		"You will get rich experience in patient care.":     false, // control
		"You will get rich support from our team.":          false, // control
		"You will get rich career prospects.":               false,
		"You will get rich and varied tasks.":               false,
		"Get rich and diverse assignments in our hospital.": false,
		"You will get rich data from our sensors.":          false,
	})
}

// Lures that were flagged before.
func TestR53LuresStillFlagged(t *testing.T) {
	r53Check(t, map[string]bool{
		"Get rich working from home!":                                      true,  // control
		"Earn £500 per week from home to support your family!":             true,  // control
		"Earn £14.50 per hour driving patients from home to dialysis.":     false, // control
		"Earn £14.50 per hour taking residents from home to day services.": false, // control
		"Get rich fast, no experience needed!":                             true,
		"Get rich online, no experience needed!":                           true,
		"Get rich online with full training!":                              true,
		"Get rich overnight with our training!":                            true,
		"Earn £500 a week from home to fit around your family!":            true,
		"Earn £500 per week from home to replace your salary!":             true,
		"Earn £500 per week from home to escape the 9 to 5!":               true,
	})
}
