package salary

import (
	"math"
	"testing"
)

// Round 74, reviewer B. A part of the minimum wage (the pay the law names for interns
// is 30 % of it) is not the whole minimum wage.
func TestR74BPartOfMinimumWage(t *testing.T) {
	full, ok := Parse("asgari ücret")
	if !ok || full.Min <= 0 {
		t.Fatalf("setup: %+v %v", full, ok)
	}
	for _, c := range []struct {
		text   string
		factor float64
		must   bool // has to be read; else "no salary" is right too
	}{
		{"Stajyer maaşı asgari ücretin %30'u", .3, false},
		{"Asgari ücretin %70'i", .7, false},
		{"asgari ücretin yarısı", .5, false},
		{"asgari ücretin 1/3'ü", 1. / 3, false},
		// controls
		{"asgari ücret + prim", 1, true},
		{"Asgari ücretin %20 fazlası", 1.2, true},
		{"Asgari ücretin 1,5 katı", 1.5, true},
		{"2 asgari ücret", 2, true},
	} {
		r, ok := Parse(c.text)
		if !ok && !c.must {
			continue
		}
		if want := full.Min * c.factor; !ok || math.Abs(r.Min-want) > 1 {
			t.Errorf("%q = %v (ok %v), want %v", c.text, r.Min, ok, want)
		}
	}
}
