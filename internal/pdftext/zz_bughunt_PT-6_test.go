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

// PT-7 (regression of PT-6): without glyph widths the end of a run is not
// known, so "School ," and a second space before the date appeared.
func TestBughuntPT7(t *testing.T) {
	text, err := viaGo(pt4BuildPDF("BT /F1 12 Tf 1 0 0 1 72 720 Tm [(University)] TJ 1 0 0 1 130 720 Tm [(, Computer Science )] TJ 1 0 0 1 490 720 Tm [(09/2023)] TJ ET"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(text); got != "University, Computer Science 09/2023" {
		t.Errorf("text = %q", text)
	}
}
