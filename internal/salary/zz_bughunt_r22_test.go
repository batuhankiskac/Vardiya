package salary

import "testing"

// SA-42: "kcal" was read as the Czech currency.
func TestBughuntR22Kcal(t *testing.T) {
	if r, ok := Parse("Günlük 2000 kcal yemek, maaş 40.000 TL"); !ok || r.Min != 40000 {
		t.Errorf("%+v %v", r, ok)
	}
	if r, ok := Parse("40000 Kč"); ok {
		t.Errorf("koruna read as %+v", r)
	}
}
