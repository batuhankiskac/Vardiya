package salary

import "testing"

// Round 21: a perk was taken for the pay when its label stood before it or in
// words the rules did not name, and amounts in unlisted currencies became lira.
func TestBughuntR21BPerksAndCurrencies(t *testing.T) {
	for text, want := range map[string]string{
		// A budget behind a joining word made the salary itself a perk (round 20).
		"$120,000 plus home office budget of $500":      "120000 USD year",
		"$120,000 salary plus learning budget ($2,000)": "120000 USD year",
		"50.000 TL maaş ve eğitim desteği 5.000 TL":     "50000 TRY month",
		// Nothing but a perk is no pay.
		"$2,000 referral bonus":                "none",
		"5.000 TL hoş geldin bonusu":           "none",
		"Aylık 4.000 TL yemek kartı":           "none",
		"Bayram ikramiyesi 5.000 TL":           "none",
		"£5,000 car allowance":                 "none",
		"Yıllık 25.000 TL eğitim bütçesi":      "none",
		"60.000 TL ikramiye dahil":             "60000 TRY month",
		"47.000 TL yemek yol desteği":          "47000 TRY month",
		"$90,000 (bonus not included)":         "90000 USD year",
		"Salary and bonus $120,000 - $140,000": "120000-140000 USD year",
		// Currencies the app cannot place.
		"₹50,000 per month":       "none",
		"15000–20000 SAR month":   "none",
		"C$90,000 - C$110,000":    "none",
		"A$120,000":               "none",
		"15.000 AZN":              "none",
		"12.000 zł brutto":        "none",
		"US$100,000 - US$120,000": "100000-120000 USD year",
		"3.500 - 4.500 € brutto":  "3500-4500 EUR month gross",
	} {
		if got := r19Read(text); got != want {
			t.Errorf("%q read as %s, want %s", text, got, want)
		}
	}
}
