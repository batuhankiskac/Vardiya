package insights

import "testing"

func TestBughuntR6cUpperTurkishSuffix(t *testing.T) {
	n := NewNormalizer()
	for _, in := range []string{"MUHASEBE BİLGİSİ", "EXCEL BİLGİSİ", "SATIŞ DENEYİMİ"} {
		c := n.Canon(in)
		if len(c) != 1 || !c[0].Known {
			t.Errorf("%q => %+v", in, c)
		}
	}
}
