package salary

import (
	"math"
	"testing"
)

// Round 76, reviewer A. reShareOf ("%10'u kadar prim") also skips "+", "," and "(": the
// usual pay of an intern, a share of the minimum wage plus meals, is not read any more.
// All readable at 544c10d but the first control.
func TestR76AShareOfMinimumWagePlusMeals(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64 // 0: not readable
	}{
		{"Asgari ücretin %30'u + yemek + yol", .3},
		{"Asgari ücretin %30'u, yemek ve yol", .3},
		{"Asgari ücretin yarısı + yemek", .5},
		{"asgari ücretin %30'u (yemek dahil)", .3},
		// controls
		{"Asgari ücretin %10'u kadar prim", 0},
		{"asgari ücretin %30'u", .3},
		{"Asgari ücretin %50'si ve yol ücreti", .5},
		{"asgari ücretin 1/3'ü + yemek kartı", 1. / 3},
		{"yarım asgari ücret + yemek", .5},
		{"Asgari ücretin %20 üzerinde", 1.2},
		{"Asgari ücret + yemek + yol", 1},
	} {
		r, ok := Parse(c.text)
		if got := r.Min / MinimumWageNetMonthly; ok != (c.factor > 0) || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f of the minimum wage (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
