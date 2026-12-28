package store

import "testing"

// One employer with and without its legal form.
func TestR92ALegalFormOfThreeLettersAndShortNames(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"Acme S.A.", "Acme", true}, {"Acme A.Ş.", "Acme", true}, {"3M A.Ş.", "3M", true}, // controls
		{"M&S", "M&Co", false}, {"C&A", "C&S", false}, {"M&S Ltd.", "M&S", true}, {"Plan A", "Plan", false},
		{"Acme S.A.S.", "Acme", true}, {"X Corp.", "X", true}, {"N A.Ş.", "N", true},
	} {
		if got := EmployerSlug(c.a) == EmployerSlug(c.b); got != c.same {
			t.Errorf("%s (%s) and %s (%s): one employer is %v", c.a, EmployerSlug(c.a), c.b, EmployerSlug(c.b), got)
		}
	}
}
