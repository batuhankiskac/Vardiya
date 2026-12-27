// file: internal/salary/zz_bughunt_r52a_test.go
package salary

import "testing"

// "Entry level 18 - 25" is a range, not grade 18.
func TestR52LevelBeforeAnHourlyRange(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Band 5 - 15.50 GBP per hour", 15.5, 15.5},   // control
		{"Salary band: 18-25 USD per hour", 18, 25},   // control
		{"Entry level: 18 - 25 USD per hour", 18, 25}, // control
		{"Entry level 18 - 25 USD per hour", 18, 25},
		{"Senior level 40-60 EUR per hour", 40, 60},
		{"Compensation band 18 - 25 USD per hour", 18, 25},
		{"Hourly pay for this level 18 - 25 USD per hour", 18, 25},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
