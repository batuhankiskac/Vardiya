package pdftext

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

func r88bPDF(objs ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var off []int
	for i, o := range objs {
		off = append(off, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range off {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

func r88bStream(dict, s string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(s), s)
}

// A CV form filled in on the computer keeps what was typed in the appearance of its fields
// (page /Annots), not in the content of the page. Without pdftotext, the normal case on
// Windows and macOS, only the empty form is read.
func TestBughuntR88BFilledForm(t *testing.T) {
	t.Setenv("PATH", "") // no pdftotext
	const labels = "BT /F1 11 Tf 40 700 Td (Name:) Tj 0 -40 Td (Work experience, employer and years, please begin with the latest:) Tj ET"
	form := func(flags int, content string) []byte {
		return r88bPDF(
			"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [6 0 R] /DA (/F1 11 Tf 0 g) /DR << /Font << /F1 5 0 R >> >> >> >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> /Annots [6 0 R] >>",
			r88bStream("", content),
			"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
			fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Tx /T (work) /V (Nurse at Isik Hospital 2019-2023) /F %d /Rect [40 620 400 640] /DA (/F1 11 Tf 0 g) /AP << /N 7 0 R >> >>", flags),
			r88bStream("/Type /XObject /Subtype /Form /BBox [0 0 360 20] /Resources << /Font << /F1 5 0 R >> >>",
				"/Tx BMC q BT /F1 11 Tf 2 5 Td (Nurse at Isik Hospital 2019-2023) Tj ET Q EMC"))
	}
	for _, c := range []struct {
		name  string
		data  []byte
		value bool
	}{
		{"filled field", form(4, labels), true},
		{"control: the same text on the page", form(2, labels+" BT /F1 11 Tf 42 625 Td (Nurse at Isik Hospital 2019-2023) Tj ET"), true},
		{"control: a hidden field", form(2, labels), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			text, method, err := Extract(context.Background(), c.data)
			if err != nil || !strings.Contains(text, "Work experience") {
				t.Fatalf("%s %q %v", method, text, err)
			}
			if n := strings.Count(text, "Isik Hospital"); (n == 1) != c.value {
				t.Errorf("read by %s: the typed value occurs %d times in %q", method, n, text)
			}
		})
	}
}
