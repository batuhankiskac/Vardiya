package pdftext

import (
	"bytes"
	"fmt"
	"testing"
)

// PT-2 (pdftext.go:29): Pages calls r.NumPage() with no recover. The library
// resolves objects lazily and panics when an xref offset is out of range, so
// a PDF whose /Root object offset points past the end of the file sails
// through pdf.NewReader (which only reads the xref table and trailer) and
// then panics inside Pages instead of honoring the (int, error) contract.
//
// This test asserts the CORRECT behavior: Pages returns (0, err), no panic.
// It fails (via the recover helper) while the bug is present.

type pt2Obj struct {
	num  int
	body string
}

// pt2BuildPDF builds a valid one-page PDF but writes `badRootOffset` as the
// xref offset of object 1 (the /Root catalog), far past the end of the file.
func pt2BuildPDF(badRootOffset int64) []byte {
	content := "BT (a) Tj ET"
	objs := []pt2Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>"},
		{4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)},
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int64{}
	for _, o := range objs {
		offsets[o.num] = int64(buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	xref := int64(buf.Len())
	fmt.Fprintf(&buf, "xref\n0 %d\n", 5)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 4; i++ {
		off := offsets[i]
		if i == 1 {
			off = badRootOffset
		}
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes()
}

func TestBughuntPT2(t *testing.T) {
	data := pt2BuildPDF(99999999) // file is a few hundred bytes; offset is past EOF
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Pages panicked on a PDF whose /Root xref offset is past EOF instead of returning (0, err): %v", r)
		}
	}()
	n, err := Pages(data)
	if err == nil {
		t.Fatalf("expected an error for an out-of-range /Root offset, got pages=%d, err=nil", n)
	}
}
