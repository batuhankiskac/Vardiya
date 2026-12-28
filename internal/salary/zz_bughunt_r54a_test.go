// file: internal/salary/zz_bughunt_r54a_test.go
package salary

import "testing"

// "Entry level 12 - 15.50" is a range: a level with a name has no number.
func TestR54ANamedLevelBeforeAnHourlyRange(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Entry level 18 - 25 USD per hour", 18, 25},       // control
		{"Entry level: 12 - 15.50 GBP per hour", 12, 15.5}, // control
		{"Band 5 - 15.50 GBP per hour", 15.5, 15.5},        // control
		{"Grade 7 - 13.05 GBP per hour", 13.05, 13.05},     // control
		{"Senior Band 6 - 18.50 GBP per hour", 18.5, 18.5}, // control
		{"Entry level 12 - 15.50 GBP per hour", 12, 15.5},
		{"Junior level 10 - 12.50 EUR per hour", 10, 12.5},
		{"Entry level 10 - 20 USD per hour", 10, 20},
		{"Senior level 40 - 80 USD per hour", 40, 80},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
