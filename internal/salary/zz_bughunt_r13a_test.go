package salary

import (
	"os"
	"strings"
	"testing"
)

func TestBughuntR13AWeekly(t *testing.T) {
	for s, want := range map[string]string{
		"$1,200 (weekly)": Week, "10.000 TL (haftalık)": Week, "$800 paid weekly": Week, "£600 pw": Week, "£600 p/w": Week,
		"$1,200 USD gross per week": Week, "$1,200.00/week": Week, "$1,200 - $1,500 a week": Week,
		"Haftalık ödeme: 10.000 TL": Week, "Weekly salary range: $1,200 - $1,500": Week, "€600 / Woche": Month,
		"$30 per hour, paid weekly": Hour, "45.000 TL aylık, haftalık 5 gün": Month,
		"$4,000 per month, 2 days a week from home": Month, "45.000 TL (haftalık 45 saat)": Month,
	} {
		if r, ok := Parse(s); !ok || r.Period != want {
			t.Errorf("%q = %v %v-%v %s per %s, want %s", s, ok, r.Min, r.Max, r.Currency, r.Period, want)
		}
	}
}

func TestBughuntR13ASpaces(t *testing.T) {
	for s, want := range map[string][2]float64{
		"35 000,00 TL": {35000, 35000}, "52 500.50 EUR": {52500.5, 52500.5}, "€45 000–€60 000": {45000, 60000},
		"1 200 000 TL": {1200000, 1200000}, "45 000 TL + 3 000 TL yemek": {45000, 45000}, "Net 45 - 60 bin TL": {45000, 60000},
		"Vollzeit 40 h, 3 500 EUR":                               {3500, 3500},
		"Sign-on bonus 5 000 USD. Salary 90 000 USD":             {90000, 90000},
		"Salary $90,000 plus sign-on bonus":                      {90000, 90000},
		"Salary incl. sign-on bonus $90,000 - $100,000 per year": {90000, 100000},
	} {
		if r, ok := Parse(s); !ok || r.Min != want[0] || r.Max != want[1] {
			t.Errorf("%q = %v %v-%v per %s", s, ok, r.Min, r.Max, r.Period)
		}
	}
}

// Every period the parser emits needs a name on screen; without one the unit is left out.
func TestBughuntR13APeriodLabels(t *testing.T) {
	for _, l := range []string{"en", "tr"} {
		b, err := os.ReadFile("../../frontend/src/i18n/" + l + "/labels.ts")
		if err != nil {
			t.Fatal(err)
		}
		_, line, _ := strings.Cut(string(b), "salaryPeriod: {")
		line, _, _ = strings.Cut(line, "}")
		for _, p := range []string{Month, Year, Hour, Day, Week} {
			if !strings.Contains(line, p+":") {
				t.Errorf("%s: no label for period %q", l, p)
			}
		}
	}
}
