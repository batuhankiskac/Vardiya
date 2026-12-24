package collect

import "testing"

// WF-19: blocks the policy does not keep still separate words.
func TestBughuntR27ABlocksSeparateWords(t *testing.T) {
	for in, want := range map[string]string{
		"<main>Aşçı</main><center>Tam zamanlı</center>": "Aşçı\nTam zamanlı",
		"Görev<hr>Aranan": "Görev\nAranan",
		"<details><summary>Yan haklar</summary>Yemek</details>": "Yan haklar\nYemek",
		"<address class=\"a\">Kadıköy</address><p>Not</p>":      "Kadıköy\nNot",
		"<formula>x</formula>y <b>k</b>alın":                    "xy kalın",
	} {
		if got := HTMLToText(SanitizeHTML(in)); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
