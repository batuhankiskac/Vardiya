// file: internal/quality/zz_bughunt_r54a_test.go
package quality

import "testing"

func TestR54ALuresAndHonestLines(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		{true, "Earn £300 per day from home!"},                                  // control
		{true, "Get rich quick!"},                                               // control
		{false, "Earn £14.50 per hour driving patients from home to dialysis."}, // control
		{false, "You will get rich and varied tasks."},                          // control
		{false, "You will get rich, varied experience."},                        // control
		// a verb of transport that moves nobody
		{true, "Earn $200 a day taking surveys from home!"},
		{true, "Earn £300 per day by taking online surveys from home!"},
		{true, "Earn $400 a day driving traffic to our links from home!"},
		{true, "Earn $500 per week collecting data from home!"},
		// other words behind "get rich"
		{true, "Get rich at home!"},
		{true, "Get rich investing in crypto!"},
		{true, "Get rich and be your own boss!"},
		{true, "Get rich - call now"},
		// "rich" before a noun again
		{false, "You will get rich, professional development."},
		{false, "You will get rich online learning content."},
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: c.text}); got != c.want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, c.want, c.text, f.Detail)
		}
	}
}
