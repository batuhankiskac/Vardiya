package salary

import "testing"

func r6(t *testing.T, s string, lo float64, per string) {
	t.Helper()
	r, ok := Parse(s)
	if !ok || r.Min != lo || r.Period != per {
		t.Errorf("%q: %+v ok=%v, want %v/%s", s, r, ok, lo, per)
	}
}

func TestBughuntR6APeriod(t *testing.T) {
	r6(t, "Annual base salary: $120,000, paid monthly", 120000, Year)
	r6(t, "Yıllık brüt maaş: 1.200.000 TL (aylık 100.000 TL)", 1200000, Year)
}

func TestBughuntR6AMealAllowance(t *testing.T) {
	r6(t, "Maaş: 40.000 + 3.000 TL yemek kartı", 40000, Month)
	r6(t, "45.000 net, 300 TL günlük yemek", 45000, Month)
}
