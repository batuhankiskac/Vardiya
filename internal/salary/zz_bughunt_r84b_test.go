package salary

import "testing"

// Round 84, reviewer B. "bis" is no word between two amounts, so a German range is read as its
// upper end alone and shown and counted as that. The other texts say the same and are read right.
func TestR84BGermanRange(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Gehalt: 48.000 - 55.000 € brutto/Jahr", 48000, 55000}, // control
		{"Salary: 48.000 to 55.000 € gross/year", 48000, 55000}, // control
		{"Gehalt: 55.000 € brutto/Jahr", 55000, 55000},          // control
		{"Gehalt: ab 48.000 € brutto/Jahr", 48000, 48000},       // control
		{"Gehalt: 48.000 bis 55.000 € brutto/Jahr", 48000, 55000},
		{"Gehalt: 48.000 € bis 55.000 € brutto/Jahr", 48000, 55000},
		{"3.200 bis 3.800 EUR brutto im Monat", 3200, 3800},
		{"15 bis 18 € pro Stunde", 15, 18},
	} {
		if r, ok := Parse(c.text); !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q: %v-%v %s (%v), want %v-%v", c.text, r.Min, r.Max, r.Period, ok, c.lo, c.hi)
		}
	}
}
