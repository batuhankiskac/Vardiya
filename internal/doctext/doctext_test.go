package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
)

// makeDocx builds a minimal .docx in memory with the given document.xml.
func makeDocx(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`,
		"word/document.xml":   documentXML,
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const docXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
 <w:body>
  <w:p><w:r><w:t>Ayşe Yılmaz</w:t></w:r></w:p>
  <w:p><w:r><w:t xml:space="preserve">Hemşire, </w:t></w:r><w:r><w:t>İstanbul</w:t></w:r></w:p>
  <w:p><w:r><w:t>Deneyim</w:t><w:br/><w:t>2019</w:t><w:tab/><w:t>Şişli Hastanesi</w:t></w:r></w:p>
  <w:tbl><w:tr>
   <w:tc><w:p><w:r><w:t>Excel</w:t></w:r></w:p></w:tc>
   <w:tc><w:p><w:r><w:t>Ehliyet B</w:t></w:r></w:p></w:tc>
  </w:tr></w:tbl>
  <w:sectPr/>
 </w:body>
</w:document>`

func TestDocxText(t *testing.T) {
	got, err := Docx(makeDocx(t, docXML))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Ayşe Yılmaz\n", "Hemşire, İstanbul\n", "Deneyim\n2019\tŞişli Hastanesi\n", "Excel", "Ehliyet B"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestExtractDispatch(t *testing.T) {
	ctx := context.Background()
	text, method, err := Extract(ctx, "cv.DOCX", makeDocx(t, docXML))
	if err != nil || method != "docx" || !strings.HasPrefix(text, "Ayşe Yılmaz\nHemşire, İstanbul") {
		t.Fatalf("docx: %q %q %v", text, method, err)
	}
	// Plain text with BOM and CRLF.
	text, method, err = Extract(ctx, "cv.txt", []byte("\xEF\xBB\xBFMuhasebe uzmanı\r\n\r\n\r\n\r\nSMMM  \r\n"))
	if err != nil || method != "text" || text != "Muhasebe uzmanı\n\nSMMM" {
		t.Fatalf("txt: %q %q %v", text, method, err)
	}
	// UTF-16 LE (Notepad "Unicode").
	u16 := []byte{0xFF, 0xFE, 0x5E, 0x01, 'o', 0} // "Şo": U+015E, U+006F
	if text, _, err = Extract(ctx, "cv.txt", u16); err != nil || text != "Şo" {
		t.Fatalf("utf16: %q %v", text, err)
	}
	if _, _, err = Extract(ctx, "cv.doc", []byte("x")); err == nil || !strings.Contains(err.Error(), "DOCX") {
		t.Fatalf("doc: %v", err)
	}
	if _, _, err = Extract(ctx, "cv.png", []byte("x")); err != ErrUnsupported {
		t.Fatalf("png: %v", err)
	}
	if _, _, err = Extract(ctx, "cv.docx", []byte("not a zip")); err == nil {
		t.Fatal("broken docx must fail")
	}
	if _, _, err = Extract(ctx, "cv.txt", nil); err == nil {
		t.Fatal("empty must fail")
	}
}
