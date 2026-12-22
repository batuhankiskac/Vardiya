package salary

import "testing"

// Regression of SA-16: any number after the period is read as the other end.
func TestBughuntR17ANumberAfterPeriod(t *testing.T) {
	for s, want := range map[string]float64{
		"$25/hour - 40 hours per week":              25,
		"€60,000 per year - 30 days vacation":       60000,
		"$100,000 per year and 25 days of vacation": 100000,
		"$5,000/month and $500 bonus":               5000,
	} {
		if r, ok := Parse(s); !ok || r.Min != want || r.Max != want {
			t.Errorf("%q: got %v to %v", s, r.Min, r.Max)
		}
	}
}
