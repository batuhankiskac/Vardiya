package salary

import "testing"

func TestBughuntR12DWeekAndSpaces(t *testing.T) {
	for _, c := range []struct {
		s      string
		lo, hi float64
		period string
	}{
		{"£600 per week", 600, 600, Week},
		{"Haftalık 12.000 TL", 12000, 12000, Week},
		{"Haftalık net ücret: 12.000 TL", 12000, 12000, Week},
		{"1200–1500 USD per week", 1200, 1500, Week},
		{"45.000 TL, haftalık 45 saat", 45000, 45000, Month},
		{"45.000 TL haftalık 45 saat", 45000, 45000, Month},
		{"Haftalık 45 saat, 45.000 TL", 45000, 45000, Month},
		{"€15 per hour, 40 hours per week", 15, 15, Hour},
		{"40 hours per week, €2,500", 2500, 2500, Month},
		{"40 hours per week €2,500", 2500, 2500, Month},
		{"Aylık 45.000 TL, haftalık izin", 45000, 45000, Month},
		{"52 500 € per year", 52500, 52500, Year},
		{"45 000 - 60 000 TL", 45000, 60000, Month},
		{"2 yıl deneyim 45 000 TL", 45000, 45000, Month},
		{"TRY 45000 per month", 45000, 45000, Month},
		{"TRY 900000-1200000 per year", 900000, 1200000, Year},
	} {
		if r, ok := Parse(c.s); !ok || r.Min != c.lo || r.Max != c.hi || r.Period != c.period {
			t.Errorf("%q = %v %v-%v per %s", c.s, ok, r.Min, r.Max, r.Period)
		}
	}
	if _, ok := Parse("TRY max. 60000 per month"); ok {
		t.Error("an upper bound alone is not a figure")
	}
}
