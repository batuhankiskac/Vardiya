package salary

import "testing"

// From round 33: in "Net 40.000 - 50.000, Brüt 55.000 - 70.000" on two lines the
// word of the second range was read as part of the first, whose lower end got lost.
func TestBughuntR34ANetAndGrossRanges(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Net maaş: 40.000 - 50.000 TL\nBrüt maaş: 55.000 - 70.000 TL", 40000, 50000},
		{"Net: 40.000 - 50.000 TL Brüt: 55.000 - 70.000 TL", 40000, 50000},
		{"Gross salary 3,000 - 4,000 EUR\nNet 2,100 - 2,700 EUR", 3000, 4000},
		{"Salary: gross £30,000 - £35,000\nNet of tax credits", 30000, 35000},
		// Still one pay, said twice.
		{"Net 42.000 TL / Brüt 55.000 TL", 42000, 42000},
		{"42.000 TL net - 55.000 TL brüt + 3.000 TL yemek", 42000, 42000},
	} {
		r, ok := Parse(c.text)
		if !ok || r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q = %v %+v, want %v-%v", c.text, ok, r, c.lo, c.hi)
		}
	}
}
