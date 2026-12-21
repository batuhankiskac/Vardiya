package salary

import "testing"

func TestBughuntR12ASignOn(t *testing.T) {
	for s, want := range map[string]float64{
		"Sign-on bonus: $5,000. Pay: $45 per hour":                  45,
		"Sign-on bonus: $5,000 - $10,000. Salary: $90,000 per year": 90000,
		"Sign-on bonus: up to $5,000. Salary: $90,000 per year":     90000,
		"Sign-on bonus of $5,000, salary $90,000 per year":          90000,
		"Sign-on bonus $5,000. Salary: $90,000 per year":            90000,
		"Salary: $90,000 per year. Sign-on bonus: $5,000":           90000,
		"$90,000 sign-on: $5,000":                                   90000,
		"Sign-on bonus: 5.000 TL":                                   5000,
	} {
		if r, ok := Parse(s); !ok || r.Min != want {
			t.Errorf("%q read as %v-%v per %s (ok=%v), want %v", s, r.Min, r.Max, r.Period, ok, want)
		}
	}
}
