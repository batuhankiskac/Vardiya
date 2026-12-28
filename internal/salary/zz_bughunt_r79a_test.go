package salary

import (
	"math"
	"testing"
)

// From R78A-4: the share is the pay when the allowance beside it is only included, or comes on top.
func TestR79AShareWithAllowanceBeside(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64
	}{
		{"Asgari ücretin %30'u yemek ücreti dahil", .3},
		{"Asgari ücretin %30'u yol ücreti hariç", .3},
		{"Asgari ücretin %30'u yemek yardımı ayrıca verilir", .3},
		{"Asgari ücretin %30'u yol parası + yemek kartı", 0}, // R80A-5: may be the allowance itself
		// controls
		{"Asgari ücretin %30'u yemek dahil", .3},
		{"Asgari ücretin %30'u + yemek ücreti", .3},
		{"Asgari ücretin %30'u, yol ücreti dahil", .3},
		{"Asgari ücretin %20'si yemek yardımı", 0},
		{"Asgari ücretin %20'si yol ücreti", 0},
		{"Asgari ücretin %20'si kadar ek ödeme", 0},
	} {
		r, ok := Parse(c.text)
		if got := r.Min / MinimumWageNetMonthly; ok != (c.factor > 0) || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f of the minimum wage (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
