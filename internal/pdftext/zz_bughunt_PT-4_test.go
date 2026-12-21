package pdftext

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// PT-4 (pdftext.go:86): viaGo does strings.ReplaceAll(t.S, "\uFFFD", ""),
// silently deleting every glyph the reader could not decode. apply/ats.go
// detects garbled extraction with strings.Contains(text, "\uFFFD"), so on the
// go-pdf path that check can never fire: undecodable characters vanish
// without a trace, and a page whose glyphs are ALL undecodable collapses to
// the "could not extract text" error instead of garbled text.
//
// This test asserts the CORRECT behavior: undecodable glyphs surface as
// U+FFFD in the extracted text (so the ATS garbled check can fire). It fails
// while the bug is present.
//
// The trigger PDF uses a font with no /Encoding and no /ToUnicode, so the
// reader decodes bytes through PDFDocEncoding, where byte 0x01 is undefined
// and decodes to U+FFFD (unicode.ReplacementChar).

type pt4Obj struct {
	num  int
	body string
}

// pt4BuildPDF builds a one-page PDF whose content stream is `content`, with a
// Type1 font that has no /Encoding and no /ToUnicode.
func pt4BuildPDF(content string) []byte {
	objs := []pt4Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>"},
		{4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)},
		{5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int64{}
	for _, o := range objs {
		offsets[o.num] = int64(buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	xref := int64(buf.Len())
	fmt.Fprintf(&buf, "xref\n0 %d\n", 6)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes()
}

func TestBughuntPT4(t *testing.T) {
	t.Run("undecodable glyph among readable text", func(t *testing.T) {
		// (A\001B): byte 0x01 is undefined in PDFDocEncoding -> U+FFFD.
		data := pt4BuildPDF("BT /F1 12 Tf 72 720 Td (A\\001B) Tj ET")
		text, err := viaGo(data)
		if err != nil {
			t.Fatalf("viaGo returned error: %v", err)
		}
		if !strings.Contains(text, "\uFFFD") {
			t.Errorf("undecodable glyph silently dropped: viaGo extracted %q; want the U+FFFD preserved so apply/ats.go's garbled check (strings.Contains(text, \"\\uFFFD\")) can fire", text)
		}
	})

	t.Run("all glyphs undecodable", func(t *testing.T) {
		data := pt4BuildPDF("BT /F1 12 Tf 72 720 Td (\\001\\002\\003) Tj ET")
		text, err := viaGo(data)
		if err != nil {
			t.Errorf("viaGo returned error %v for a page whose glyphs are all undecodable; want garbled text containing U+FFFD, not a could-not-extract error", err)
		}
		if !strings.Contains(text, "\uFFFD") {
			t.Errorf("viaGo extracted %q; want U+FFFD present so the garbled check fires", text)
		}
	})
}
