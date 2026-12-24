package salary

import "testing"

func TestBughuntR33CPay(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
		cur    string
		period string
	}{
		// The two ends carry an abbreviated period.
		{"Pay range: $16.90/hr. - $19.50/hr.", 16.9, 19.5, USD, Hour},
		{"USD $55,000.00/Yr. - USD $65,000.00/Yr.", 55000, 65000, USD, Year},
		{"$25/hr. - 40 hours per week", 25, 25, USD, Hour},
		{"$5,000/mo. and $500 bonus", 5000, 5000, USD, Month},
		// One pay, said net and gross, is no range.
		{"Net 42.000 TL / Brüt 55.000 TL", 42000, 42000, TRY, Month},
		{"Net maaş: 42.000 TL - Brüt maaş: 55.000 TL", 42000, 42000, TRY, Month},
		{"42.000 TL net / 55.000 TL brüt", 42000, 42000, TRY, Month},
		{"Brüt 55.000 TL / Net 42.000 TL", 55000, 55000, TRY, Month},
		{"Net 30.000 TL - Net 45.000 TL (brüt 60.000 TL)", 30000, 45000, TRY, Month},
		{"30.000 TL net - 45.000 TL net, brüt 60.000 TL", 30000, 45000, TRY, Month},
		{"Net 30.000 - 45.000 TL (brüt 40.000 - 60.000 TL)", 30000, 45000, TRY, Month},
		{"Brüt 40.000 TL - 60.000 TL", 40000, 60000, TRY, Month},
	} {
		r, ok := Parse(c.text)
		if !ok || r.Min != c.lo || r.Max != c.hi || r.Currency != c.cur || r.Period != c.period {
			t.Errorf("%q = %v %+v, want %v-%v %s %s", c.text, ok, r, c.lo, c.hi, c.cur, c.period)
		}
	}
}
