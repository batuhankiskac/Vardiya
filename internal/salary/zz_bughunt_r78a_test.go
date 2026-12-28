package salary

import (
	"math"
	"testing"
)

// Round 78, reviewer A. From R77A-5: an allowance named as a share of the minimum wage is
// read as the monthly pay. Not read (right) at 4b6177f.
func TestR78AAllowanceAsShareOfMinimumWage(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64 // 0: no pay
	}{
		{"Asgari ücretin %20'si yemek yardımı", 0},
		{"Asgari ücretin %20'si yol ücreti", 0},
		{"Asgari ücretin %20'si ek ödeme", 0},
		{"Asgari ücretin %20'si harcırah", 0},
		// controls
		{"Asgari ücretin %20'si kadar ek ödeme", 0},
		{"Asgari ücretin %20'si prim", 0},
		{"Asgari ücretin %30'u yemek + yol", .3},
		{"Asgari ücretin %30'u yol ve yemek dahil", .3},
		{"Asgari ücretin %30'u ek olarak yemek kartı", .3},
		{"Asgari ücretin yarısı yemek ve yol karşılanır", .5},
		{"Asgari ücretin %30'u staj ücreti", .3},
	} {
		r, ok := Parse(c.text)
		if got := r.Min / MinimumWageNetMonthly; ok != (c.factor > 0) || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f of the minimum wage (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
