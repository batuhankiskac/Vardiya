package salary

import "testing"

// The rate of overtime is not the period of the pay, and a number of visits is
// not an amount.
func TestBughuntR28APay(t *testing.T) {
	for _, c := range []struct {
		text   string
		ok     bool
		min    float64
		period string
	}{
		{"38.000 TL, saat başı mesai ücreti 250 TL", true, 38000, Month},
		{"38.000 TL, saat başı fazla mesai ücreti 1.250 TL", true, 38000, Month},
		{"Günlük 1.500 TL, saat başı mesai 200 TL", true, 1500, Day},
		{"Saat başı 250 TL", true, 250, Hour},
		{"Saat başı ücret 250 TL", true, 250, Hour},
		{"$45 per visit, 5-7 visits a day", false, 0, ""},
		{"Paket başı 60 TL, günde 25-30 paket", false, 0, ""},
		{"Maaş 30.000, paket başı 25 TL", true, 30000, Month},
		{"$22/hr, $40 per visit", true, 22, Hour},
	} {
		r, ok := Parse(c.text)
		if ok != c.ok || ok && (r.Min != c.min || r.Period != c.period) {
			t.Errorf("%s: %v %v %s", c.text, ok, r.Min, r.Period)
		}
	}
}
