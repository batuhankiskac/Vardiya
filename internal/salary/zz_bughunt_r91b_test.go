package salary

import "testing"

type r91bCase struct {
	text     string
	ok       bool
	min, max float64
	cur, per string
}

func r91bCheck(t *testing.T, cases []r91bCase) {
	t.Helper()
	for _, c := range cases {
		r, ok := Parse(c.text)
		if ok != c.ok || ok && (r.Min != c.min || r.Max != c.max || r.Currency != c.cur || c.per != "" && string(r.Period) != c.per) {
			t.Errorf("%q: %v %v-%v %s per %s, want %v %v-%v %s per %s", c.text, ok, r.Min, r.Max, r.Currency, r.Period, c.ok, c.min, c.max, c.cur, c.per)
		}
	}
}

// "120k-150k" names no currency and is not read; written "120-150k" it became lira.
func TestBughuntR91BThousandsWithoutCurrency(t *testing.T) {
	r91bCheck(t, []r91bCase{
		{text: "120-150k"},
		{text: "100 - 120k base"},
		{text: "base 90-110k + equity"},
		// Controls: right today.
		{text: "120k-150k"},
		{text: "45K"},
		{"£35-40k DOE", true, 35000, 40000, "GBP", "year"},
		{"$60-80k", true, 60000, 80000, "USD", "year"},
		{"45k-60k TL", true, 45000, 60000, "TRY", "month"},
		{"60-70 bin TL net", true, 60000, 70000, "TRY", "month"},
		{"45.000 – 60.000", true, 45000, 60000, "TRY", "month"},
	})
}

// German thousands ("T€", "Tsd. €") became an hourly wage of 45 to 55 euros.
func TestBughuntR91BGermanThousands(t *testing.T) {
	for _, text := range []string{"45-55 T€", "45 T€", "50-60 Tsd. €", "60 Tsd. Euro", "50-60 tausend Euro"} {
		if r, ok := Parse(text); ok && r.Min < 1000 {
			t.Errorf("%q read as %v-%v %s per %s", text, r.Min, r.Max, r.Currency, r.Period)
		}
	}
	r91bCheck(t, []r91bCase{ // controls: right today
		{"55-65 K€", true, 55000, 65000, "EUR", "year"},
		{"15,50 € pro Stunde", true, 15.5, 15.5, "EUR", "hour"},
		{text: "45-55 TEUR"},
	})
}
