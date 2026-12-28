package salary

import (
	"math"
	"testing"
)

func TestR80AShareBeside(t *testing.T) {
	for _, c := range []struct {
		text   string
		factor float64
	}{
		{"Asgari ücretin %20'si yol ücreti ayrıca yemek kartı", 0},
		{"Asgari ücretin %20'si yemek yardımı + yol ücreti", 0},
		{"Asgari ücretin %20'si yemek ücreti + servis", 0},
		{"Asgari ücretin %20'si yol ücreti karşılanır", 0},
		{"Asgari ücretin %30'u yol ve yemek ücreti dahil", .3},
		{"Asgari ücretin %30'u yemek ve yol ücreti hariç", .3},
		{"Asgari ücretin %30'u yemek kartı ayrıca verilir", .3},
		{"Asgari ücretin %30'u yemek yardımı dahil değildir", .3},
		{"Asgari ücretin %20'si yemek yardımı", 0},
		{"Asgari ücretin %30'u yemek ücreti dahil", .3},
	} {
		r, ok := Parse(c.text)
		got := r.Min / MinimumWageNetMonthly
		if ok != (c.factor > 0) || math.Abs(got-c.factor) > .001 {
			t.Errorf("%q is %.2f (ok %v), want %.2f", c.text, got, ok, c.factor)
		}
	}
}
