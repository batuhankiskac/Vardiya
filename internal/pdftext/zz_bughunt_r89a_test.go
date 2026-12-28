package pdftext

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
)

func r89aHex(s string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

func r89aRead(t *testing.T, annots string, extra ...string) (string, error) {
	t.Helper()
	t.Setenv("PATH", "") // no pdftotext
	objs := append([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> /Annots " + annots + " >>",
		r88bStream("", "BT /F1 11 Tf 40 700 Td (Work experience) Tj ET"),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}, extra...)
	text, _, err := Extract(context.Background(), r88bPDF(objs...))
	return text, err
}

// Firefox draws a typed value that Helvetica cannot show (ş, ğ, ı, İ) with a font of its
// own: two bytes for each UTF-16 unit, /ToUnicode only the name /Identity-H. The field has
// the text itself in /V.
func TestR89ATurkishValueTypedInFirefox(t *testing.T) {
	for _, c := range []struct{ name, value, font string }{
		{"control: Helvetica", "Nurse at Ege Hospital", "/F1 11 Tf 2 5 Td (Nurse at Ege Hospital) Tj"},
		{"control: no drawing", "Hemşire, İzmir Işık Hastanesi", ""},
		{"the font of Firefox", "Hemşire, İzmir Işık Hastanesi", "/F2 11 Tf 2 5 Td <" + r89aHex("Hemşire, İzmir Işık Hastanesi") + "> Tj"},
	} {
		t.Run(c.name, func(t *testing.T) {
			look := ""
			if c.font != "" {
				look = "/AP << /N 6 0 R >>"
			}
			text, err := r89aRead(t, "[<< /Subtype /Widget /FT /Tx /Rect [40 620 400 640] /V <FEFF"+r89aHex(c.value)+"> "+look+" >>]",
				r88bStream("/Subtype /Form /BBox [0 0 360 20] /Resources << /Font << /F1 5 0 R /F2 7 0 R >> >>", "/Tx BMC q BT "+c.font+" ET Q EMC"),
				"<< /Type /Font /Subtype /Type0 /BaseFont /Fake /Encoding /Identity-H /ToUnicode /Identity-H /DescendantFonts [8 0 R] >>",
				"<< /Type /Font /Subtype /CIDFontType0 /BaseFont /Fake /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /DW 1000 >>")
			if err != nil || !strings.Contains(text, c.value) {
				t.Errorf("%q %v, want %q in it", text, err, c.value)
			}
		})
	}
}

// What the annotations of a file add is bounded, as what its forms draw is.
func TestR89AManyLargeNotes(t *testing.T) {
	note := "<< /Subtype /FreeText /Rect [0 0 9 9] /Contents (" + strings.Repeat("Nurse in Izmir ", 1<<16) + ") >>"
	for _, n := range []int{1, 60} {
		text, err := r89aRead(t, "["+strings.Repeat("6 0 R ", n)+"]", note)
		if err != nil || !strings.Contains(text, "Work experience") {
			t.Fatalf("control: %v", err)
		}
		if len(text) > maxContent {
			t.Errorf("%d references to one note of 1 MB: %d MB of text", n, len(text)>>20)
		}
	}
}

// A damaged list of annotations (links, too) does not cost the text of the page.
func TestR89ADamagedAnnots(t *testing.T) {
	for _, obj := range []string{"[]", "[ << /Subtype /Link >> )", "<< /A"} {
		text, err := r89aRead(t, "6 0 R", obj)
		if err != nil || !strings.Contains(text, "Work experience") {
			t.Errorf("%q: %q %v", obj, text, err)
		}
	}
}
