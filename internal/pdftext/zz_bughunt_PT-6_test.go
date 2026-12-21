package pdftext

import (
	"strings"
	"testing"
)

// PT-6 (regression of PT-4): dropping the phantom newline the reader emits
// after a TJ array glued separately placed words together ("AyseYilmaz").
func TestBughuntPT6(t *testing.T) {
	text, err := viaGo(pt4BuildPDF("BT /F1 12 Tf 1 0 0 1 72 720 Tm [(Ayse)] TJ 1 0 0 1 110 720 Tm [(Yilmaz)] TJ 1 0 0 1 72 700 Tm [(Satis)] TJ ET"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(text), " "); got != "Ayse Yilmaz Satis" {
		t.Errorf("text = %q", text)
	}
}
