package pdftext

import (
	"bytes"
	"context"
	"fmt"
	"testing"
)

// PT-1 (pdftext.go:76): viaGo calls into github.com/ledongthuc/pdf with no
// recover, and that library panics on malformed content streams (e.g. a Tj
// operator with the wrong operand count, or an unknown /Filter). A CV with a
// corrupt content stream must make Extract return an error, not panic and
// crash the whole desktop app.
//
// This test asserts the CORRECT behavior: Extract returns an error and does
// not panic. It fails (via the recover helper) while the bug is present.

type pt1Obj struct {
	num  int
	body string
}

// pt1BuildPDF assembles a minimal, structurally valid one-page PDF whose
// content stream is `content` and whose stream dict carries `dictExtra`.
func pt1BuildPDF(content, dictExtra string) []byte {
	objs := []pt1Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>"},
		{4, fmt.Sprintf("<< /Length %d %s >>\nstream\n%s\nendstream", len(content), dictExtra, content)},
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

func TestBughuntPT1(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		content   string
		dictExtra string
	}{
		{"wrong Tj operand count", "BT (a) (b) Tj ET", ""},
		{"unknown /Filter", "BT (a) Tj ET", "/Filter /Foo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := pt1BuildPDF(tc.content, tc.dictExtra)
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Extract panicked on a malformed PDF instead of returning an error: %v", r)
				}
			}()
			_, _, err := Extract(ctx, data)
			if err == nil {
				t.Fatalf("expected an error for a malformed content stream, got nil")
			}
		})
	}
}
