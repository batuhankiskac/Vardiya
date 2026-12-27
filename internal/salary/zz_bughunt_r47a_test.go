package salary

import "testing"

func TestR47BandWithARange(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Pay band: £45,000 - £55,000", 45000, 55000}, // control
		{"Grade 12 - $45,000", 45000, 45000},          // control (new in round 46, must stay)
		{"Salary band 45.000 - 55.000 TL", 45000, 55000},
		{"Salary scale: 45,000 - 55,000 GBP", 45000, 55000},
		{"Pay grade: 80,000 - 95,000 USD", 80000, 95000},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v %v-%v, want %v-%v", c.text, ok, r.Min, r.Max, c.lo, c.hi)
		}
	}
}

func TestR47AsgariPlusNet(t *testing.T) {
	const w = MinimumWageNetMonthly
	for _, s := range []string{
		"Asgari ücret + 5.000 TL net", // control
		"Asgari ücret + 5.000 net",
		"Asgari ücret + 5.000, yemek, servis",
	} {
		if r, ok := Parse(s); !ok || r.Min != round2(w+5000) {
			t.Errorf("%q: %v %v, want %v", s, ok, r.Min, w+5000)
		}
	}
}
