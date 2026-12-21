package pdftext

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/ledongthuc/pdf"
)

// PT-5 (pdftext.go:29): Pages returns r.NumPage(), which is just the
// file-declared /Count of the root /Pages node, with no cross-check against
// the real page tree. A PDF declaring /Count 3 over a one-page tree makes
// Pages report 3, and downstream code that trusts it (the typst fit loop,
// CheckPDF's pages<=1 decision in apply/ats.go) misjudges the document.
//
// This test asserts the CORRECT behavior: Pages reports the number of pages
// actually in the tree (or an error on mismatch). It fails while the bug is
// present.

type pt5Obj struct {
	num  int
	body string
}

// pt5BuildPDF builds a PDF whose page tree holds `actualPages` real /Page
// kids while the /Pages node declares /Count declaredCount.
func pt5BuildPDF(declaredCount int64, actualPages int) []byte {
	content := "BT (a) Tj ET"
	objs := []pt5Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
	}
	kids := ""
	for i := 0; i < actualPages; i++ {
		num := 3 + i*2
		kids += fmt.Sprintf("%d 0 R ", num)
		objs = append(objs,
			pt5Obj{num, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents " + fmt.Sprintf("%d", num+1) + " 0 R >>"},
			pt5Obj{num + 1, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)},
		)
	}
	objs = append(objs, pt5Obj{2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, declaredCount)})

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int64{}
	maxNum := 0
	for _, o := range objs {
		if o.num > maxNum {
			maxNum = o.num
		}
		offsets[o.num] = int64(buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	xref := int64(buf.Len())
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxNum+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxNum; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxNum+1, xref)
	return buf.Bytes()
}

func TestBughuntPT5(t *testing.T) {
	data := pt5BuildPDF(3, 1) // declares 3 pages, tree holds 1

	// Setup guard (independent of any fix in this package): the library must
	// parse the file, see exactly one real page in the tree, and report the
	// file-declared count of 3.
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("test setup: library rejected the PDF: %v", err)
	}
	if r.Page(1).V.IsNull() {
		t.Fatalf("test setup: page 1 unexpectedly null")
	}
	if !r.Page(2).V.IsNull() {
		t.Fatalf("test setup: page 2 unexpectedly present; tree should hold exactly 1 page")
	}
	if n := r.NumPage(); n != 3 {
		t.Fatalf("test setup: NumPage = %d, want declared 3", n)
	}

	n, err := Pages(data)
	if err != nil {
		// Detecting the count/tree mismatch and reporting an error is also
		// correct behavior.
		return
	}
	if n != 1 {
		t.Errorf("Pages = %d for a PDF whose page tree holds 1 page but declares /Count 3; want the real tree counted (1), not the file-declared count", n)
	}
}
