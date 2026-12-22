package salary

import "testing"

// Thousands written with a space: "52 500 €" was read as 52 to 500 €.
func TestBughuntR12BSpaceThousands(t *testing.T) {
	for _, s := range []string{"52 500 € per year", "52\u00a0500 € per year", "52\u202f500 € par an", "42 500 TL", "45 000 - 60 000 TL"} {
		r, ok := Parse(s)
		if ok && r.Max/r.Min > 5 {
			t.Errorf("%q = %v to %v %s/%s", s, r.Min, r.Max, r.Currency, r.Period)
		}
	}
}

// Weekly pay was read as monthly pay (a quarter of the real amount).
func TestBughuntR12BWeeklyPay(t *testing.T) {
	for _, s := range []string{"£600 per week", "Haftalık 12.000 TL", "1200–1500 USD per week"} {
		if r, ok := Parse(s); ok && r.Period == Month {
			t.Errorf("%q = %v to %v %s per %s", s, r.Min, r.Max, r.Currency, r.Period)
		}
	}
}
