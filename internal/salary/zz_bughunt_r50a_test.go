// file: internal/salary/zz_bughunt_r50a_test.go
package salary

import "testing"

// Hourly and daily bands have two small numbers: the first one is no grade.
func TestR50HourlyBandKeepsItsLowEnd(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Band 5 - £15.50 per hour", 15.5, 15.5},      // control
		{"Level 3 - $45/hour", 45, 45},                // control
		{"Salary band: $45 - $60 per hour", 45, 60},   // control
		{"Salary band: 120-150k USD", 120000, 150000}, // control
		{"Salary band: 18-25 USD per hour", 18, 25},
		{"Pay scale: 15 - 20 GBP per hour", 15, 20},
		{"Pay scale: 12.50-15.50 EUR/hour", 12.5, 15.5},
		{"Pay band: 90-120 EUR per day", 90, 120},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
