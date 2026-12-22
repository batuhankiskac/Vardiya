package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBughuntDX1(t *testing.T) {
	// "Mühendis, İş güvenliği" in Windows-1254 (legacy Turkish Notepad "ANSI").
	data := []byte("M\xfchendis, \xdd\xfe g\xfcvenli\xf0i")
	got, _, err := Extract(context.Background(), "cv.txt", data)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Mühendis, İş güvenliği" {
		t.Fatalf("got %q", got)
	}
}

func TestBughuntDX2(t *testing.T) {
	const ns = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"word/document.xml": `<w:document ` + ns + `><w:body><w:p><w:r><w:t>Deneyim</w:t></w:r></w:p></w:body></w:document>`,
		"word/header1.xml":  `<w:hdr ` + ns + `><w:p><w:r><w:t>deniz@example.com</w:t></w:r></w:p></w:hdr>`,
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	got, err := Docx(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "deniz@example.com") {
		t.Fatalf("header contact line dropped, got %q", got)
	}
}

func TestBughuntDX1Damaged(t *testing.T) {
	got, _, err := Extract(context.Background(), "cv.txt", []byte("Mühendis güvenliği \xff şirket"))
	if err != nil || got != "Mühendis güvenliği  şirket" {
		t.Fatalf("damaged UTF-8 = %q, %v", got, err)
	}
}
