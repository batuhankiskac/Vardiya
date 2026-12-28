package salary

import (
	"math"
	"testing"
)

// Round 77, reviewer A. R76A-4 is half fixed: without a sign between the share and the meals
// the pay is still not read. Not read at eba8dbe either, right at 544c10d.
func TestR77AShareOfMinimumWageThenMeals(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64 // 0: not readable
	}{
		{"Asgari ücretin %30'u yemek + yol", .3},
		{"Asgari ücretin %30'u yol ve yemek dahil", .3},
		{"Asgari ücretin %30'u ek olarak yemek kartı", .3},
		{"Asgari ücretin yarısı yemek ve yol karşılanır", .5},
		// controls
		{"Asgari ücretin %30'u + yemek + yol", .3},
		{"Asgari ücretin %30'u ve yemek", .3},
		{"Asgari ücretin %10'u kadar prim", 0},
		{"Asgari ücretin %10'u tutarında ikramiye", 0},
		{"Asgari ücretin %20'si prim", 0},
	} {
		r, ok := Parse(c.text)
		if got := r.Min / MinimumWageNetMonthly; ok != (c.factor > 0) || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f of the minimum wage (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
