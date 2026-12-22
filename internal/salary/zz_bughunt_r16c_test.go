package salary

import "testing"

// Both ends carry the period (the form LinkedIn shows): the upper end is lost.
func TestBughuntR16CPeriodOnBothEnds(t *testing.T) {
	for _, c := range []struct {
		s      string
		lo, hi float64
		period string
	}{
		{"$120,000/yr - $150,000/yr", 120000, 150000, Year},
		{"$120K/yr - $150K/yr", 120000, 150000, Year},
		{"$50/hr - $60/hr", 50, 60, Hour},
		{"50.000 TL/ay - 70.000 TL/ay", 50000, 70000, Month},
	} {
		r, ok := Parse(c.s)
		if !ok || r.Min != c.lo || r.Max != c.hi || r.Period != c.period {
			t.Errorf("Parse(%q) = %v-%v per %s, want %v-%v per %s", c.s, r.Min, r.Max, r.Period, c.lo, c.hi, c.period)
		}
	}
}
