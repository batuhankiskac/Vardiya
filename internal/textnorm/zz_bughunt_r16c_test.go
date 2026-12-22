package textnorm

import "testing"

func TestBughuntR16CFoldForms(t *testing.T) {
	for _, c := range [][2]string{
		{"Mühendis", "Mu\u0308hendis"},     // decomposed letters, as macOS writes them
		{"İşçi", "I\u0307s\u0327c\u0327i"}, //
		{"Certified", "Certi\ufb01ed"},     // ligature in a PDF
		{"école", "École"}, {"são", "SÃO"}, {"kraków", "KRAKÓW"}, {"ärzte", "ÄRZTE"},
	} {
		if a, b := Key(c[0]), Key(c[1]); a != b {
			t.Errorf("Key(%q) = %q, Key(%q) = %q", c[0], a, c[1], b)
		}
	}
}
