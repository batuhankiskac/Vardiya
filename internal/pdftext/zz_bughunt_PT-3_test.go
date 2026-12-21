package pdftext

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"
)

// PT-3 (pdftext.go:69): viaGo's page loop is bounded only by the file-declared
// /Count (`for i := 1; i <= r.NumPage(); i++`), with no cap and no context
// check. A PDF declaring /Count 2000000000 makes Extract spin effectively
// forever (and /Count near MaxInt64 makes i++ overflow into a literal
// infinite loop), hanging the app.
//
// This test asserts the CORRECT behavior: Extract returns promptly (bounded
// loop / error). It fails via a 5s timeout while the bug is present. The
// goroutine is abandoned on failure; the test process exits without waiting
// for it.

type pt3Obj struct {
	num  int
	body string
}

// pt3BuildPDF builds a valid one-page PDF whose /Pages node declares
// /Count declaredCount while /Kids holds a single real page.
func pt3BuildPDF(declaredCount int64) []byte {
	content := "BT (a) Tj ET"
	objs := []pt3Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, fmt.Sprintf("<< /Type /Pages /Kids [3 0 R] /Count %d >>", declaredCount)},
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
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes()
}

func TestBughuntPT3(t *testing.T) {
	const declared = 2000000000
	data := pt3BuildPDF(declared)

	// Setup guard (independent of any fix in this package): the library must
	// parse the file and report the file-declared count, so the input really
	// reaches the unbounded loop.
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("test setup: library rejected the PDF: %v", err)
	}
	if n := r.NumPage(); n != declared {
		t.Fatalf("test setup: NumPage = %d, want %d", n, declared)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = Extract(context.Background(), data)
	}()
	select {
	case <-done:
		// Returned promptly: the loop is bounded (bug not present).
	case <-time.After(5 * time.Second):
		t.Fatal("Extract did not return within 5s for a PDF declaring /Count 2000000000: the page loop is bounded only by the file-declared count (no cap, no context check)")
	}
}
