package salary

import "testing"

// "Tsd." with the currency elsewhere: before the range, or once for both numbers.
func TestR92AGermanThousandsElsewhere(t *testing.T) {
	for _, c := range []struct {
		text     string
		min, max float64
	}{
		{"45-55 Tsd. €", 45000, 55000}, // controls
		{"45 T€ - 55 T€", 45000, 55000},
		{"€45-55k", 45000, 55000},
		{"50 Tsd. - 60 Tsd. €", 50000, 60000},
		{"50 Tsd. bis 60 Tsd. Euro", 50000, 60000},
		{"€ 45-55 Tsd.", 45000, 55000},
	} {
		if r, ok := Parse(c.text); ok && (r.Min != c.min || r.Max != c.max) { // not read at all would be fine
			t.Errorf("%q: %v-%v %s per %s, want %v-%v", c.text, r.Min, r.Max, r.Currency, r.Period, c.min, c.max)
		}
	}
}
