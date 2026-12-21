package salary

import "testing"

func TestBughuntR8APerks(t *testing.T) {
	for _, c := range []struct {
		in  string
		v   float64
		per string
	}{
		{"6.000 TL yemek kartı dahil 45.000 TL", 45000, Month},
		{"5.000 TL yemek ve yol ücreti dahil, net 40.000 TL", 40000, Month},
		{"3.000 TL yol ücreti hariç 40.000 TL net maaş", 40000, Month},
		{"45.000 TL maaş, günlük 300 TL yemek", 45000, Month},
		{"40.000 TL net maaş. Yıllık 80.000 TL prim", 40000, Month},
	} {
		r, ok := Parse(c.in)
		if !ok || r.Min != c.v || r.Period != c.per {
			lo, _ := r.Monthly()
			t.Errorf("%q: got %v per %s (= %.0f a month), want %v per %s", c.in, r.Min, r.Period, lo, c.v, c.per)
		}
	}
}
