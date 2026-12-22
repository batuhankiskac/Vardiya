package salary

import "testing"

func TestBughuntR16MNoRangeWithoutJoin(t *testing.T) {
	r, _ := Parse("50.000 TL/ay 10.000 TL prim")
	if r.Max != 50000 {
		t.Errorf("%+v", r)
	}
}
