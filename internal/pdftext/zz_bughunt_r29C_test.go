package pdftext

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func r29cPDF(content string, font ...string) []byte {
	objs := append([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}, font...)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	xref := "0000000000 65535 f \n"
	for i, o := range objs {
		xref += fmt.Sprintf("%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	at := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n%strailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref, len(objs)+1, at)
	return b.Bytes()
}

// r29cSubset is a font as LibreOffice writes it: the letters of text get the
// codes 1, 2, 3 ... in the order they appear. It returns the codes as well.
func r29cSubset(text string) (font []string, hex func(string) string) {
	codes := map[rune]int{}
	var m strings.Builder
	for _, r := range text {
		if codes[r] == 0 {
			codes[r] = len(codes) + 1
			fmt.Fprintf(&m, "<%02X> <%04X>\n", codes[r], r)
		}
	}
	cmap := fmt.Sprintf("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n1 begincodespacerange\n<00> <FF>\nendcodespacerange\n%d beginbfchar\n%sendbfchar\nendcmap\nend\nend", len(codes), m.String())
	widths := strings.Repeat("500 ", len(codes)+1)
	return []string{
		fmt.Sprintf("<< /Type /Font /Subtype /TrueType /BaseFont /BAAAAA+Sample /FirstChar 0 /LastChar %d /Widths [%s] /ToUnicode 6 0 R >>", len(codes), widths),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap),
	}, func(s string) string {
		var b strings.Builder
		for _, r := range s {
			fmt.Fprintf(&b, "%02X", codes[r])
		}
		return "<" + b.String() + ">"
	}
}

// Every PDF of LibreOffice lost one letter: the tenth of each font.
func TestBughuntR29CTenthLetter(t *testing.T) {
	font, hex := r29cSubset("Ayla Deniz ogretmen B2")
	if strings.Count(font[1], "<0A>") != 1 {
		t.Fatal("no letter has the code 10")
	}
	content := "BT /F1 12 Tf 1 0 0 1 72 720 Tm [" + hex("Ayla Den") + " -10 " + hex("iz ogret") + "] TJ 1 0 0 1 72 700 Tm " + hex("ogretmen") + " Tj 1 0 0 1 300 700 Tm " + hex("B2") + " Tj " +
		"1 0 0 1 72 680 Tm " + hex("ogret") + " Tj 1 0 0 1 102 680 Tm " + hex("men") + " Tj ET"
	text, err := viaGo(r29cPDF(content, font...))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(text), "Ayla Deniz ogret\nogretmen B2\nogretmen"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

// Table cells and dates at the right margin in a two-byte font (Chrome, Google Docs).
func TestBughuntR29CCellsInTwoByteFont(t *testing.T) {
	cmap := "/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n1 beginbfrange\n<0020> <007E> <0020>\nendbfrange\nendcmap\nend\nend"
	font := []string{
		"<< /Type /Font /Subtype /Type0 /BaseFont /AAAAAA+Sample /Encoding /Identity-H /ToUnicode 6 0 R /DescendantFonts [7 0 R] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap),
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /AAAAAA+Sample /DW 1000 /W [32 [250] 33 126 500] >>",
	}
	hex := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			fmt.Fprintf(&b, "%04X", r)
		}
		return "<" + b.String() + "> Tj "
	}
	content := "BT /F1 12 Tf 1 0 0 1 72 720 Tm " + hex("English") + "1 0 0 1 200 720 Tm " + hex("B2") +
		"1 0 0 1 72 700 Tm " + hex("Hosp") + "1 0 0 1 96 700 Tm " + hex("ital") + "ET"
	text, err := viaGo(r29cPDF(content, font...))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(text), "English B2\nHospital"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
