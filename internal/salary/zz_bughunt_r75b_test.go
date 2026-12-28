package salary

import "testing"

// Round 75, reviewer B. The same pay written in two currencies is no range: its
// ends would be 45,000 lira and 1,500 dollars under one currency.
func TestR75BTwoCurrenciesAreNoRange(t *testing.T) {
	type pay struct {
		min, max float64
		cur      string
	}
	for _, c := range []struct {
		text string
		want []pay // any of them; for two currencies "not readable" is right as well
		two  bool
	}{
		{"45.000 TL / 1.500 USD", []pay{{45000, 45000, TRY}, {1500, 1500, USD}}, true},
		{"45.000 TL - 1.500 USD", []pay{{45000, 45000, TRY}, {1500, 1500, USD}}, true},
		{"1.500 $ - 45.000 ₺", []pay{{45000, 45000, TRY}, {1500, 1500, USD}}, true},
		{"€3.000 - ₺120.000", []pay{{120000, 120000, TRY}, {3000, 3000, EUR}}, true},
		// Controls.
		{"45.000 TL veya 1.500 USD", []pay{{45000, 45000, TRY}}, false},
		{"45.000 TL (1.500 USD)", []pay{{45000, 45000, TRY}}, false},
		{"50.000 TL - 60.000 TL", []pay{{50000, 60000, TRY}}, false},
		{"45.000 - 55.000 TL", []pay{{45000, 55000, TRY}}, false},
		{"$1.000 - $2.000", []pay{{1000, 2000, USD}}, false},
		{"USD 90,000 - 110,000", []pay{{90000, 110000, USD}}, false},
	} {
		r, ok := Parse(c.text)
		if !ok && c.two {
			continue
		}
		found := false
		for _, w := range c.want {
			found = found || ok && r.Min == w.min && r.Max == w.max && r.Currency == w.cur
		}
		if !found {
			t.Errorf("%q: %v-%v %s per %s (read: %v), want one of %v", c.text, r.Min, r.Max, r.Currency, r.Period, ok, c.want)
		}
	}
}
