package pdftext

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"
)

func r24PDF(ops string) []byte {
	var z, b bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("BT /F1 10 Tf " + ops + "ET"))
	w.Close()
	objs := []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/Resources<</Font<</F1 5 0 R>>>>/Contents [4 0 R]>>",
		fmt.Sprintf("<</Length %d/Filter/FlateDecode>>\nstream\n%s\nendstream", z.Len(), z.String()),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"}
	b.WriteString("%PDF-1.4\n")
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
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

// PT-7: a small file that unpacks to a huge page is refused, an ordinary one is read.
func TestBughuntR24HugePage(t *testing.T) {
	if got, err := viaGo(r24PDF("(Hello) Tj ")); err != nil || !strings.Contains(got, "Hello") {
		t.Errorf("%q %v", got, err)
	}
	if got, err := viaGo(r24PDF(strings.Repeat("(aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) Tj ", 100000))); err == nil {
		t.Errorf("%d bytes of text from a page of 5 MB", len(got))
	}
}
