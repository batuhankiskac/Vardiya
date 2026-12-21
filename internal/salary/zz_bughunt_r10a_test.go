package salary

import "testing"

func TestBughuntR10ASignOnBonusFirst(t *testing.T) {
	for _, c := range []struct {
		in string
		v  float64
	}{
		{"$10,000 sign-on bonus, $120,000 base", 120000},
		{"$5,000 sign on bonus. $80,000 - $90,000 per year", 80000},
		{"5.000 € sign-on bonus + 60.000 €", 60000},
	} {
		if r, ok := Parse(c.in); !ok || r.Min != c.v {
			t.Errorf("%q: got %v per %s, want %v", c.in, r.Min, r.Period, c.v)
		}
	}
}
