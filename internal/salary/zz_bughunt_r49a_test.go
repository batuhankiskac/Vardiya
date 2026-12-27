// file: internal/salary/zz_bughunt_r49a_test.go
package salary

import "testing"

func TestR49GradeBesideAnHourlyWage(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Grade 12 - $45,000", 45000, 45000},      // control
		{"Pay Grade 107 - $52,000", 52000, 52000}, // control
		{"Grade 12: $25.50 per hour", 25.5, 25.5}, // control
		{"Grade 12 - $25.50 per hour", 25.5, 25.5},
		{"Band 5 - £15.50 per hour", 15.5, 15.5},
		{"Level 3 - $45/hour", 45, 45},
		{"Level 2 - $30 - $40 per hour", 30, 40},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}

func TestR49BandOfThreeDigitThousands(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Ücret: 120-150 bin TL", 120000, 150000},            // control
		{"Salary band 120.000 - 150.000 TL", 120000, 150000}, // control
		{"Pay Grade 107 - $52,000 - $61,000", 52000, 61000},  // control
		{"Salary band: 120-150k USD", 120000, 150000},
		{"Salary band: 120-150.000 TL", 120000, 150000},
		{"Kademe: 120-150 bin TL", 120000, 150000},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}

func TestR49AsgariPlusWithoutPerks(t *testing.T) {
	const w = MinimumWageNetMonthly
	for s, extra := range map[string]float64{
		"Asgari ücret + 5.000 TL":                      5000, // control
		"Asgari ücret + 5.000 TL (yemek kartı)":        0,    // control
		"Asgari ücret + 5.000 TL (yemek ve yol hariç)": 5000, // passes by the word between
		"Asgari ücret + 5.000 TL (yemek hariç)":        5000,
		"Asgari ücret + 5.000 TL (prim hariç)":         5000,
		"Asgari ücret + 5.000 TL (mesai hariç)":        5000,
	} {
		if r, ok := Parse(s); !ok || r.Min != round2(w+extra) {
			t.Errorf("%q: %v %v, want %v", s, ok, r.Min, round2(w+extra))
		}
	}
}
