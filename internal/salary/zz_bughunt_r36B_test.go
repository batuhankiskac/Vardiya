package salary

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// A currency code written without a space is a currency.
func TestBughuntR36BGluedCurrency(t *testing.T) {
	for _, c := range []struct {
		text     string
		min, max float64
		cur, per string
	}{
		{"35.000USD", 35000, 35000, USD, ""},
		{"3500EUR / month", 3500, 3500, EUR, Month},
		{"EUR3500 per month", 3500, 3500, EUR, Month},
		{"Saatlik 250TL", 250, 250, TRY, Hour},
		{"2.550TL günlük", 2550, 2550, TRY, Day},
		{"40binTL", 40000, 40000, TRY, Month},
		{"30 400TL", 30400, 30400, TRY, Month},
		{"70 bin ila 109binTL", 70000, 109000, TRY, Month},
		{"40.000 TL", 40000, 40000, TRY, Month},
	} {
		r, ok := Parse(c.text)
		if !ok || r.Min != c.min || r.Max != c.max || r.Currency != c.cur || c.per != "" && r.Period != c.per {
			t.Errorf("%q = %+v %v, want %v-%v %s %s", c.text, r, ok, c.min, c.max, c.cur, c.per)
		}
	}
	for _, text := range []string{"90000CAD", "CAD90000", "php8.2 ve mysql", "usd1"} {
		if r, ok := Parse(text); ok {
			t.Errorf("%q must not be read as a pay: %+v", text, r)
		}
	}
}

// Property: a pay written in a usual form reads back as itself.
func TestBughuntR36BPayReadsBack(t *testing.T) {
	r := rand.New(rand.NewPCG(36, 1))
	pick := func(v ...string) string { return v[r.IntN(len(v))] }
	group := func(n int, sep string) string {
		if n < 1000 {
			return fmt.Sprint(n)
		}
		return fmt.Sprintf("%d%s%03d", n/1000, sep, n%1000)
	}
	for range 4000 {
		lo := 30000 + 500*r.IntN(100)
		hi := lo + 1000*(1+r.IntN(30))
		cur, per, text := TRY, Month, ""
		if r.IntN(2) == 0 {
			text = pick("", "Maaş: ", "Aylık ", "Net ") + group(lo, ".") + pick("-", " - ", " – ", " ile ") + group(hi, ".") + pick(" TL", "TL", " ₺", "TRY") + pick("", " + yemek + yol", " arası")
		} else {
			cur, per = USD, Year
			code := pick("$", "USD ", "USD")
			text = pick("", "Salary: ") + code + group(lo, ",") + pick(" - ", "-", " to ") + code + group(hi, ",") + pick(" per year", "/year", " a year") + pick("", " + bonus", ", DOE")
		}
		got, ok := Parse(text)
		if !ok || got.Min != float64(lo) || got.Max != float64(hi) || got.Currency != cur || got.Period != per {
			t.Fatalf("%q = %+v %v, want %d-%d %s %s", text, got, ok, lo, hi, cur, per)
		}
	}
}
