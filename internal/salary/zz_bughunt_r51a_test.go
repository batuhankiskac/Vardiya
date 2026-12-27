// file: internal/salary/zz_bughunt_r51a_test.go
package salary

import "testing"

// The number of a pay grade is no low end, also when the currency is a word.
func TestR51GradeBeforeAnHourlyWage(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Band 5 - £15.50 per hour", 15.5, 15.5},    // control
		{"Grade 12 - 45,000 USD", 45000, 45000},     // control
		{"Pay scale: 15 - 20 GBP per hour", 15, 20}, // control
		{"Salary band: 18-25 USD per hour", 18, 25}, // control
		{"Band 5 - 15.50 GBP per hour", 15.5, 15.5},
		{"Grade 7 - 28.50 USD per hour", 28.5, 28.5},
		{"Level 3 - 45 USD/hour", 45, 45},
		{"Derece 8 - 150 TL/saat", 150, 150},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
