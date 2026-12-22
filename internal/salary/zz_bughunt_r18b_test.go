package salary

import "testing"

type r18bPay struct {
	in     string
	lo, hi float64
	period string
}

func r18bRun(t *testing.T, cases []r18bPay) {
	t.Helper()
	for _, c := range cases {
		r, ok := Parse(c.in)
		if !ok || r.Min != c.lo || r.Max != c.hi || r.Period != c.period {
			t.Errorf("%q = %v-%v %s (%v), want %v-%v %s", c.in, r.Min, r.Max, r.Period, ok, c.lo, c.hi, c.period)
		}
	}
}

// Regression against origin/main: weekly working time before the pay.
func TestBughuntR18BWeeklyHoursTR(t *testing.T) {
	r18bRun(t, []r18bPay{
		{"45 saat/hafta 40.000 TL", 40000, 40000, Month},
		{"Çalışma: 45 saat/hafta Ücret: 40.000 TL", 40000, 40000, Month},
		{"5 gün/hafta 40.000 TL net", 40000, 40000, Month},
	})
}

// Regression against origin/main: a small monthly perk after yearly pay.
func TestBughuntR18BYearlyPayMonthlyPerk(t *testing.T) {
	r18bRun(t, []r18bPay{
		{"Annual salary $90,000, monthly allowance $200", 90000, 90000, Year},
		{"Annual salary €60,000, monthly €50 sports budget", 60000, 60000, Year},
		{"Yıllık brüt maaş 1.200.000 TL, aylık 750 TL internet desteği", 1200000, 1200000, Year},
	})
}

// Wrong in both versions.
func TestBughuntR18BBothWrong(t *testing.T) {
	r18bRun(t, []r18bPay{
		{"40.000 TL maaş, yıllık 14 gün izin", 40000, 40000, Month},
		{"Band 5 £28,407 to £34,581 a year", 28407, 34581, Year},
		{"Yemek kartı 6.000 TL, maaş 50.000 TL", 50000, 50000, Month},
	})
}
