package interview

import (
	"encoding/json"
	"strings"
	"testing"
)

func r16aCheck(fact, action string) error {
	raw := json.RawMessage(reply(strings.Replace(goodQ, "Sayfalama ve filtreleme uç noktalarını ekledim.", action, 1)))
	return validator(map[string]string{"exp.atolye.b1": fact}, nil)(raw)
}

// Regression of IV-4: a number written together with its unit (or the day of a
// date) no longer grounds anything: the whole preparation is rejected.
func TestBughuntR16AUnitGluedToNumber(t *testing.T) {
	for _, c := range [][2]string{
		{"Aylık 50.000TL ciro yaptı.", "Aylık 50.000 TL ciro yaptım."},
		{"25kg koli taşıdı.", "I carried boxes of 25 kg."},
		{"Moved 500GB of data.", "I moved 500 GB of data."},
		{"15/06/2025 günü açılışı yönetti.", "15 Haziran 2025 açılışını yönettim."},
	} {
		if err := r16aCheck(c[0], c[1]); err != nil {
			t.Errorf("%q -> %q: whole prep rejected: %v", c[0], c[1], err)
		}
	}
}

// The other direction: an invented number with its unit passes.
func TestBughuntR16AInventedNumberWithUnit(t *testing.T) {
	for _, s := range []string{"I moved 500GB of data.", "Aylık 50.000TL ciro yaptım.", "25kg koliler taşıdım."} {
		if r16aCheck("Depoda çalıştı.", s) == nil {
			t.Errorf("invented number accepted: %q", s)
		}
	}
}
