package doctext

import (
	"strings"
	"testing"
)

func TestBughuntR29CDocx(t *testing.T) {
	run := func(s string) string { return `<w:r>` + s + `</w:r>` }
	for name, c := range map[string][2]string{
		"alignment tab in a header": {r24Doc(`<w:p>` + run(`<w:t>Ali Veli</w:t>`) + run(`<w:ptab w:relativeTo="margin" w:alignment="right" w:leader="none"/>`) + run(`<w:t>ali@example.com</w:t>`) + `</w:p>`),
			"Ali Veli\tali@example.com"},
		"text box in a line": {r24Doc(`<w:p>` + run(`<w:t>Ali Veli</w:t>`) + run(`<w:drawing><w:txbxContent>`+r24P("0532 000 00 00")+`</w:txbxContent></w:drawing>`) + `</w:p>`),
			"Ali Veli\n0532 000 00 00"},
		"strict document": {strings.ReplaceAll(r24Doc(r24P("Ali Veli")), "http://schemas.openxmlformats.org/wordprocessingml/2006/main", "http://purl.oclc.org/ooxml/wordprocessingml/main"),
			"Ali Veli"},
	} {
		if got, err := Docx(r24Docx(map[string]string{"word/document.xml": c[0]})); err != nil || strings.TrimSpace(got) != c[1] {
			t.Errorf("%s: %q %v, want %q", name, got, err, c[1])
		}
	}
}
