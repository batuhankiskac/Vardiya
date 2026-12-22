package salary

import "testing"

// SA-7 covered "$5,000 sign-on bonus, salary ..."; the label may come first.
func TestBughuntR11ASignOnLabelFirst(t *testing.T) {
	for s, want := range map[string]float64{
		"Sign-on bonus: $5,000. Salary: $90,000 per year": 90000,
		"Sign-on bonus: 10.000 TL, maaş: 60.000 TL":       60000,
	} {
		if r, ok := Parse(s); !ok || r.Min != want {
			t.Errorf("%q read as %v per %s, want %v", s, r.Min, r.Period, want)
		}
	}
}
