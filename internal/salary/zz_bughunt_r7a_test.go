package salary

import "testing"

func TestBughuntR7A(t *testing.T) {
	for _, c := range []struct {
		in     string
		lo, hi float64
		cur, p string
	}{
		{"€400 paid monthly", 400, 400, EUR, Month},
		{"Stipend: $450, paid monthly", 450, 450, USD, Month},
		{"Aylık ödeme: 400 €", 400, 400, EUR, Month},
		{"400 € aylık ödenir", 400, 400, EUR, Month},
		{"Monthly payment: €450", 450, 450, EUR, Month},
		{"1.500 TL daily payment", 1500, 1500, TRY, Day},
		{"1.500 TL paid daily", 1500, 1500, TRY, Day},
		{"Maaş 45.000 TL yemek ve yol dahil, 5.000 TL performans primi", 45000, 45000, TRY, Month},
		{"45.000 TL + yol + yemek", 45000, 45000, TRY, Month},
		{"40.000 - 50.000 TL yemek dahil", 40000, 50000, TRY, Month},
		{"40.000 TL prim + 28.000 TL maaş", 28000, 28000, TRY, Month},
		{"50.000 TL aylık 600.000 TL yıllık", 50000, 50000, TRY, Month},
		{"$100,000 bonus eligible, $10,000 sign-on", 100000, 100000, USD, Year},
		{"$25 hourly 2026 summer internship", 25, 25, USD, Hour},
		{"€12 hourly 1040 hours", 12, 12, EUR, Hour},
		{"30.000 TL net aylık, yemek kartı 6.000 TL", 30000, 30000, TRY, Month},
		{"Net 1.000 € aylık, 200 € yol", 1000, 1000, EUR, Month},
		{"800 € yol dahil, 100 € prim", 800, 800, EUR, Month},
		{"800 € + 3.000 TL yemek", 800, 800, EUR, Month},
	} {
		r, ok := Parse(c.in)
		if !ok || r.Min != c.lo || r.Max != c.hi || r.Currency != c.cur || r.Period != c.p {
			t.Errorf("%q: got %+v ok=%v", c.in, r, ok)
		}
	}
}
