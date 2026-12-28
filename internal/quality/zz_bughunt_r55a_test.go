// file: internal/quality/zz_bughunt_r55a_test.go
package quality

import "testing"

// Not only people are taken from a home to another place for a wage.
func TestR55AJourneysFromHome(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		{true, "Earn £300 per day from home!"},                                   // control
		{true, "Earn $200 a day taking surveys from home!"},                      // control
		{false, "Earn £15 per hour driving patients from home to dialysis."},     // control
		{false, "Earn £15 per hour delivering medicines from home to hospital."}, // control
		{false, "Earn £13 per hour transporting pets from home to vet."},
		{false, "Earn £14 per hour driving members from home to the day centre."},
		{false, "Earn £14 per hour collecting laundry from home to home."},
		{false, "Earn £15 per hour moving furniture from home to home."},
		{false, "Earn £14.50 per hour collecting blood samples from home to lab."},
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: c.text}); got != c.want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, c.want, c.text, f.Detail)
		}
	}
}
