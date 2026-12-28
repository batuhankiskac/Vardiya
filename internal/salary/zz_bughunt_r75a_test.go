package salary

import (
	"math"
	"testing"
)

// Round 75, reviewer A. "%20 üzerinde" is more than the minimum wage: "üzerinde" and
// "üstünde" begin with the letter partOf takes for the case ending of "%20'si".
func TestR75AAboveMinimumWage(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64
	}{
		{"Asgari ücretin %20 üzerinde", 1.2},
		{"asgari ücretin %50 üstünde maaş", 1.5},
		{"asgari ücretin yüzde 30 üstü", 1.3},
		{"asgari ücretin %20 üzeri", 1.2},
		// controls
		{"asgari ücretin %20 fazlası", 1.2},
		{"asgari ücretin %30'u", .3},
		{"Asgari ücretin %70'i", .7},
		{"asgari ücretin yarısı", .5},
		{"asgari ücretin 1,5 katı", 1.5},
		{"asgari ücret", 1},
	} {
		r, ok := Parse(c.text)
		if got := r.Min / MinimumWageNetMonthly; !ok || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f of the minimum wage (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
