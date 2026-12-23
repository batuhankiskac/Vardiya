package salary

import "testing"

// The rate of overtime is not the period of the pay, also behind a colon or
// without a currency.
func TestBughuntR29AOvertime(t *testing.T) {
	for _, c := range []struct {
		text   string
		min    float64
		period string
	}{
		{"Net 40.000 TL (saat başı mesai: 220 TL)", 40000, Month},
		{"38.000 TL (saat başı fazla mesai: 1.250 TL)", 38000, Month},
		{"38.000 TL, saat başı mesai 90 TL", 38000, Month},
		{"35-40 bin TL, saat başı mesai 250", 35000, Month},
		{"42.000 TL, saat başı ek mesai ücreti 250 TL", 42000, Month},
		{"200 TL saat başı, mesai 300 TL", 200, Hour},
		{"200 TL saatlik mesai ücreti", 200, Hour},
		{"1.500 TL günlük, mesai 9 saat", 1500, Day},
		{"Günlük 1.500 TL, saat başı mesai: 200 TL", 1500, Day},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.min || r.Period != c.period {
			t.Errorf("%s: %v %v %s", c.text, ok, r.Min, r.Period)
		}
	}
}
