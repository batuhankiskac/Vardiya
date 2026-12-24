package grounding

import "testing"

// Regression of AP-36: counts glued to an ordinary word are claims.
func TestBughuntR18AGluedCounts(t *testing.T) {
	for s, n := range map[string]string{
		"500users": "500", "100kullanıcı": "100", "25kişi": "25", "150müşteri": "150", "10years": "10", "15yrs": "15", "20saat": "20", "20gün": "20",
	} {
		if !Numbers("I managed "+s, false)[n] {
			t.Errorf("%s is not counted", s)
		}
	}
}
