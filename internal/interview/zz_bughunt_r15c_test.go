package interview

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBughuntR15COutlineNumbers(t *testing.T) {
	q := func(action string) json.RawMessage {
		return json.RawMessage(reply(strings.Replace(goodQ, "Sayfalama ve filtreleme uç noktalarını ekledim.", action, 1)))
	}
	for _, c := range [][2]string{
		{"Günde 10 bin sipariş işledi.", "I processed 10,000 orders a day."},
		{"İki kişilik ekipte çalıştı.", "I worked in a team of 2."},
		{"Üç kişilik ekipte çalıştı.", "3 kişilik ekipte çalıştım."},
	} {
		if err := validator(map[string]string{"exp.atolye.b1": c[0]}, nil)(q(c[1])); err != nil {
			t.Errorf("%q -> %q: whole prep rejected: %v", c[0], c[1], err)
		}
	}
}
