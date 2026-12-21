package salary

import "testing"

func TestBughuntSA1(t *testing.T) {
	for _, s := range []string{"3-5 yıl deneyim, 45.000 TL", "2026 yılı için 45.000 TL", "09:00-18:00 mesai, maaş 45.000 TL", "25 yaş üstü adaylara 45.000 TL"} {
		if r, ok := Parse(s); ok && r.Min != 45000 {
			t.Errorf("Parse(%q) = %.0f-%.0f %s", s, r.Min, r.Max, r.Currency)
		}
	}
}

func TestBughuntSA2(t *testing.T) {
	for _, s := range []string{"45.000 TL maaş, yıllık izin", "45.000 TL maaş + günlük yemek ücreti", "Aylık 45.000 TL net, yıllık 2 ikramiye"} {
		if r, ok := Parse(s); !ok || r.Period != Month {
			t.Errorf("Parse(%q) = %.0f %s ok=%v", s, r.Min, r.Period, ok)
		}
	}
}

func TestBughuntSAKept(t *testing.T) {
	for s, want := range map[string]Result{
		"40-50 bin":                             {Min: 40000, Max: 50000, Period: Month},
		"2 yıl deneyimliye 40-50 bin TL":        {Min: 40000, Max: 50000, Period: Month},
		"$20 - $25 per hour":                    {Min: 20, Max: 25, Period: Hour},
		"$120k - $150k annually + daily lunch":  {Min: 120000, Max: 150000, Period: Year},
		"yıllık brüt 900.000 TL":                {Min: 900000, Max: 900000, Period: Year},
		"40.000 TL - 50.000 TL":                 {Min: 40000, Max: 50000, Period: Month},
		"USD 90,000 per year, 14 days of leave": {Min: 90000, Max: 90000, Period: Year},
		"günlük 1.500 TL + yemek":               {Min: 1500, Max: 1500, Period: Day},
	} {
		r, ok := Parse(s)
		if !ok || r.Min != want.Min || r.Max != want.Max || r.Period != want.Period {
			t.Errorf("Parse(%q) = %.0f-%.0f %s ok=%v", s, r.Min, r.Max, r.Period, ok)
		}
	}
}
