// file: internal/salary/zz_bughunt_r53a_test.go
package salary

import "testing"

// A grade is no low end, whatever word stands before it and however near it is
// to the wage.
func TestR53GradeBeforeAnHourlyWage(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Band 5 - 15.50 GBP per hour", 15.5, 15.5},        // control
		{"Band 8 - £15.10 per hour", 15.1, 15.1},           // control
		{"Entry level 18 - 25 USD per hour", 18, 25},       // control
		{"Senior level 40-60 EUR per hour", 40, 60},        // control
		{"Compensation band 18 - 25 USD per hour", 18, 25}, // control
		{"Senior Band 6 - 18.50 GBP per hour", 18.5, 18.5},
		{"Junior grade 3 - 14.20 GBP per hour", 14.2, 14.2},
		{"Band 8 - 15.10 GBP per hour", 15.1, 15.1},
		{"Grade 7 - 13.05 GBP per hour", 13.05, 13.05},
		{"Grade 10 - 18.75 USD per hour", 18.75, 18.75},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
