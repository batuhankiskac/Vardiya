package doctext

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

const r24ns = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

func r24Docx(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range files {
		f, _ := z.Create(n)
		f.Write([]byte(c))
	}
	z.Close()
	return b.Bytes()
}

func r24P(s string) string { return `<w:p><w:r><w:t>` + s + `</w:t></w:r></w:p>` }
func r24Doc(s string) string {
	return `<w:document ` + r24ns + `><w:body>` + s + `</w:body></w:document>`
}

// DX-3 to DX-6.
func TestBughuntR24Docx(t *testing.T) {
	ftr := `<w:ftr ` + r24ns + `>` + r24P("ali@example.com") + `</w:ftr>`
	moved := `<w:p><w:moveFrom w:id="1"><w:r><w:t>Led a team</w:t></w:r></w:moveFrom></w:p><w:p><w:moveTo w:id="2"><w:r><w:t>Led a team</w:t></w:r></w:moveTo></w:p>`
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"footer":        {map[string]string{"word/document.xml": r24Doc(r24P("Experience")), "word/footer1.xml": ftr, "word/footer2.xml": ftr}, "Experience\nali@example.com"},
		"moved text":    {map[string]string{"word/document.xml": r24Doc(moved)}, "Led a team"},
		"numbered main": {map[string]string{"word/document2.xml": r24Doc(r24P("Ali Veli"))}, "Ali Veli"},
	} {
		if got, err := Docx(r24Docx(c.files)); err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	files := map[string]string{"word/document.xml": r24Doc(r24P("x"))}
	for i := range 60 {
		files[fmt.Sprintf("word/header%d.xml", i)] = `<w:hdr ` + r24ns + `>` + r24P(fmt.Sprint(i)+strings.Repeat("A", 1<<20)) + `</w:hdr>`
	}
	if got, err := Docx(r24Docx(files)); err != nil || len(got) > 30<<20 {
		t.Errorf("%d bytes of page headers, %v", len(got), err)
	}
}
