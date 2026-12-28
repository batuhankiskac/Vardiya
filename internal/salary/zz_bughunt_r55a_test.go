// file: internal/salary/zz_bughunt_r55a_test.go
package salary

import "testing"

// A named level may have a number of its own: it is not the low end of the pay.
func TestR55ANumberOfANamedLevel(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Entry level 12 - 15.50 GBP per hour", 12, 15.5}, // control
		{"Senior level 40 - 80 USD per hour", 40, 80},     // control
		{"Level 3 - 22.50 EUR per hour", 22.5, 22.5},      // control
		{"Entry level 2 - 12.08 GBP per hour", 12.08, 12.08},
		{"Mid level 3 - 18.50 GBP per hour", 18.5, 18.5},
		{"Senior level 5 - 65 USD per hour", 65, 65},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
