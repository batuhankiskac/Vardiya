package salary

import "testing"

// Regression of SA-17: a range whose period stands only at its first end, before
// the amounts, or that is joined with "and".
func TestBughuntR18ARangePeriodOnce(t *testing.T) {
	for _, c := range []struct {
		s      string
		lo, hi float64
	}{
		{"between $120,000 per year and $150,000 per year", 120000, 150000},
		{"between $25/hour and $30/hour", 25, 30},
		{"$25/hour - $30", 25, 30},
		{"$120,000/year – $150,000 USD", 120000, 150000},
		{"120.000 TL/yıl - 150.000 TL", 120000, 150000},
		{"aylık 50.000 TL - aylık 60.000 TL", 50000, 60000},
	} {
		if r, ok := Parse(c.s); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%s: %v-%v, want %v-%v", c.s, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
