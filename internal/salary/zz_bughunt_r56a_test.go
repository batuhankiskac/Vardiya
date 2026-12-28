package salary

import "testing"

func TestR56ALowWageBehindALevel(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Entry level 12 - 25 USD per hour", 12, 25},         // control
		{"Entry level: 7 - 15 USD per hour", 7, 15},          // control
		{"Entry level 2 - 12.08 GBP per hour", 12.08, 12.08}, // control
		{"Entry level 7 - 15 USD per hour", 7, 15},
		{"Entry level 5 - 10 USD per hour", 5, 10},
		{"Junior level 3 - 6 EUR per hour", 3, 6},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q = %v-%v (%v), want %v-%v", c.text, r.Min, r.Max, ok, c.lo, c.hi)
		}
	}
}

// Half a month's pay is no monthly pay, wherever the words stand.
func TestR56AHalfMonthPay(t *testing.T) {
	for text, period := range map[string]string{
		"2500 USD per month":                  "month", // control
		"$60,000 per year, paid semi-monthly": "year",  // control
		"2500 USD semi-monthly":               "",      // control
		"2500 USD/semi-monthly":               "",
		"2500 USD per semi-month":             "",
		"Semi-monthly salary: 2500 USD":       "",
		"2500 - 3000 USD, semi-monthly":       "",
		"2500 USD (semi-monthly)":             "",
	} {
		if r, _ := Parse(text); r.Period != period {
			t.Errorf("%q is %v per %q, want %q", text, r.Min, r.Period, period)
		}
	}
}
