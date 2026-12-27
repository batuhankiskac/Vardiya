package salary

import "testing"

func TestBughuntR48AsgariPlusInBrackets(t *testing.T) {
	const w = MinimumWageNetMonthly
	for s, extra := range map[string]float64{
		"Asgari ücret + 5.000 net":           5000, // control
		"Asgari ücret + 5.000 prim":          0,    // control
		"Asgari ücret + 5.000 (prim)":        0,
		"Asgari ücret + 5.000 (yemek kartı)": 0,
		"Asgari ücret + 1500 (yol ücreti)":   0,
	} {
		if r, ok := Parse(s); !ok || r.Min != round2(w+extra) {
			t.Errorf("%q: %v %v, want %v", s, ok, r.Min, round2(w+extra))
		}
	}
}

func TestBughuntR48GradeOfThreeDigits(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Grade 12 - $45,000", 45000, 45000},             // control
		{"Salary band 45.000 - 55.000 TL", 45000, 55000}, // control
		{"Pay Grade 107 - $52,000", 52000, 52000},
		{"Pay Grade 107 - $52,000 - $61,000", 52000, 61000},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
