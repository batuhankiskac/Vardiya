package salary

import "testing"

func TestR46AsgariPlus(t *testing.T) {
	const w = MinimumWageNetMonthly
	for _, c := range []struct {
		text string
		want float64 // 0: the bare minimum wage, or no figure
	}{
		{"Asgari ücret + 5.000 TL", w + 5000}, // control
		{"Asgari ücret + 5.000 TL prim", 0},   // control
		{"Asgari ücret + 10.000 TL'ye kadar prim", 0},
		{"Asgari ücret + 5.000 TL'ye varan prim", 0},
		{"Asgari ücret + 3.000-5.000 TL prim", 0},
		{"Asgari ücret + 5.000 TL satış primi", 0},
		{"Asgari ücret + 100 TL paket başı", 0},
		{"Asgari ücret + 45 saat mesai", 0},
		{"Asgari ücret + 250 TL/gün yemek", 0},
		{"Asgari ücret + 5 bin TL", w + 5000},
	} {
		r, ok := Parse(c.text)
		if c.want == 0 && ok && r.Min != w || c.want > 0 && (!ok || r.Min != round2(c.want)) {
			t.Errorf("%q: %v %v-%v", c.text, ok, r.Min, r.Max)
		}
	}
}
