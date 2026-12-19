package salary

import "testing"

func bp(b bool) *bool { return &b }

func TestParse(t *testing.T) {
	cases := []struct {
		in       string
		ok       bool
		min, max float64
		cur, per string
		net      *bool
	}{
		{"35.000 - 45.000 TL", true, 35000, 45000, TRY, Month, nil},
		{"35.000-45.000 TL", true, 35000, 45000, TRY, Month, nil},
		{"35.000 TL - 45.000 TL", true, 35000, 45000, TRY, Month, nil},
		{"35.000 ile 45.000 TL arası", true, 35000, 45000, TRY, Month, nil},
		{"45 bin TL net", true, 45000, 45000, TRY, Month, bp(true)},
		{"45-60 bin TL", true, 45000, 60000, TRY, Month, nil},
		{"45 bin - 60 bin TL brüt", true, 45000, 60000, TRY, Month, bp(false)},
		{"₺40.000", true, 40000, 40000, TRY, Month, nil},
		{"₺40.000 - ₺55.000 net", true, 40000, 55000, TRY, Month, bp(true)},
		{"TL 30.000 - 40.000", true, 30000, 40000, TRY, Month, nil},
		{"30000-40000 TRY", true, 30000, 40000, TRY, Month, nil},
		{"Aylık 52.500 TL", true, 52500, 52500, TRY, Month, nil},
		{"Yıllık 600.000 TL", true, 600000, 600000, TRY, Year, nil},
		{"1,5 milyon TL yıllık", true, 1500000, 1500000, TRY, Year, nil},
		{"250 TL saatlik", true, 250, 250, TRY, Hour, nil},
		{"1.200 TL günlük", true, 1200, 1200, TRY, Day, nil},
		{"35.000 TL x 14 maaş", true, 35000, 35000, TRY, Month, nil},
		{"Asgari ücret", true, MinimumWageNetMonthly, MinimumWageNetMonthly, TRY, Month, bp(true)},
		{"ASGARİ ÜCRET + yemek + yol", true, MinimumWageNetMonthly, MinimumWageNetMonthly, TRY, Month, bp(true)},
		{"Asgari ücretin 2 katı", true, 2 * MinimumWageNetMonthly, 2 * MinimumWageNetMonthly, TRY, Month, bp(true)},
		{"€50k–60k/yr", true, 50000, 60000, EUR, Year, nil},
		{"€50k - €60k per year", true, 50000, 60000, EUR, Year, nil},
		{"$25/hr", true, 25, 25, USD, Hour, nil},
		{"$25 - $35 per hour", true, 25, 35, USD, Hour, nil},
		{"$120,000 - $150,000", true, 120000, 150000, USD, Year, nil},
		{"$80k-$100k", true, 80000, 100000, USD, Year, nil},
		{"£45,000 per annum", true, 45000, 45000, GBP, Year, nil},
		{"USD 3,000/month", true, 3000, 3000, USD, Month, nil},
		{"€2.500 net/ay", true, 2500, 2500, EUR, Month, bp(true)},
		{"3.500 EUR gross monthly", true, 3500, 3500, EUR, Month, bp(false)},
		{"100 USD/hour", true, 100, 100, USD, Hour, nil},
		{"40000", true, 40000, 40000, TRY, Month, nil},
		{"Maaş + prim", false, 0, 0, "", "", nil},
		{"Rekabetçi maaş", false, 0, 0, "", "", nil},
		{"Competitive salary", false, 0, 0, "", "", nil},
		{"Görüşmede belirlenecek", false, 0, 0, "", "", nil},
		{"up to $90k", false, 0, 0, "", "", nil},
		{"en fazla 60.000 TL", false, 0, 0, "", "", nil},
		{"60.000 TL'ye kadar", false, 0, 0, "", "", nil},
		{"", false, 0, 0, "", "", nil},
		{"50k", false, 0, 0, "", "", nil}, // no currency: ambiguous
		{"CA$253K – CA$316K", false, 0, 0, "", "", nil},
		{"CAD 85k - 105k", false, 0, 0, "", "", nil},
		{"US$50k - 60k", true, 50000, 60000, USD, Year, nil},
		{"$240K – $400K • Offers Equity • Plus up to 20% bonus", true, 240000, 400000, USD, Year, nil},
		{"2 yıl deneyim", false, 0, 0, "", "", nil},
	}
	for _, c := range cases {
		got, ok := Parse(c.in)
		if ok != c.ok {
			t.Errorf("%q: ok=%v want %v (%+v)", c.in, ok, c.ok, got)
			continue
		}
		if !ok {
			continue
		}
		if got.Min != c.min || got.Max != c.max || got.Currency != c.cur || got.Period != c.per {
			t.Errorf("%q: got %+v want min=%v max=%v %s/%s", c.in, got, c.min, c.max, c.cur, c.per)
		}
		if (got.Net == nil) != (c.net == nil) || (got.Net != nil && *got.Net != *c.net) {
			t.Errorf("%q: net=%v want %v", c.in, got.Net, c.net)
		}
	}
}

func TestParseNum(t *testing.T) {
	for in, want := range map[string]float64{"35.000": 35000, "35,000": 35000, "1.234,56": 1234.56, "1,234.56": 1234.56, "45": 45, "1,5": 1.5, "50.5": 50.5, "1.500": 1500, "2.500.000": 2500000} {
		if got, ok := parseNum(in); !ok || got != want {
			t.Errorf("parseNum(%q)=%v,%v want %v", in, got, ok, want)
		}
	}
}

func TestMonthly(t *testing.T) {
	if got := ToMonthly(120000, Year); got != 10000 {
		t.Errorf("year: %v", got)
	}
	if got := ToMonthly(100, Hour); got != 19500 {
		t.Errorf("hour: %v", got)
	}
	if got := ToMonthly(1000, Day); got != 22000 {
		t.Errorf("day: %v", got)
	}
}
