package salary

import "testing"

func TestBughuntR9APayWithPerks(t *testing.T) {
	for _, c := range []struct {
		in  string
		v   float64
		per string
	}{
		{"Günlük 900 TL yemek ve yol karşılanır", 900, Day},
		{"Günlük 1.500 TL yemek", 1500, Day},
		{"Yıllık 480.000 TL yemek ve servis", 480000, Year},
		{"60.000 € sign-on bonus 5.000 €", 60000, Year},
	} {
		r, ok := Parse(c.in)
		if !ok || r.Min != c.v || r.Period != c.per {
			lo, _ := r.Monthly()
			t.Errorf("%q: got %v per %s (= %.0f a month), want %v per %s", c.in, r.Min, r.Period, lo, c.v, c.per)
		}
	}
}
