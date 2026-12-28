package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Word shows a link as its text; the address is in the relationships of the part. A CV
// says "LinkedIn", and the address behind it was lost.
func TestBughuntR90BLinkTargets(t *testing.T) {
	const ns = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	const rel = `<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" TargetMode="External" `
	link := func(id, text string) string {
		return `<w:hyperlink r:id="` + id + `"><w:r><w:t>` + text + `</w:t></w:r></w:hyperlink>`
	}
	parts := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<w:document` + ns + `><w:body><w:p><w:r><w:t>Ada Example</w:t></w:r></w:p><w:p>` +
			link("rId1", "LinkedIn") + `<w:r><w:t xml:space="preserve"> | </w:t></w:r>` + link("rId2", "https://github.com/ada") + `<w:r><w:t xml:space="preserve"> | </w:t></w:r>` +
			link("rId3", "ada@example.com") + `</w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			rel + `Id="rId1" Target="https://www.linkedin.com/in/ada-example"/>` + rel + `Id="rId2" Target="https://github.com/ada"/>` + rel + `Id="rId3" Target="mailto:ada@example.com"/></Relationships>`,
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range parts {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	got, _, err := Extract(context.Background(), "cv.docx", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Ada Example", "LinkedIn", "https://github.com/ada", "ada@example.com"} { // controls
		if strings.Count(got, s) != 1 {
			t.Errorf("control: %q is not in the text once: %q", s, got)
		}
	}
	if !strings.Contains(got, "linkedin.com/in/ada-example") {
		t.Errorf("the address behind the word LinkedIn is lost: %q", got)
	}
}

// Older files write a link as a field; a table of contents is a field as well.
func TestR90FieldLinks(t *testing.T) {
	fld := func(code, text string) string {
		return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> ` + code + ` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>` + text + `</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	}
	for body, want := range map[string]string{
		fld(`HYPERLINK "https://ada.example/cv"`, "Portfolio"):     "Portfolio (https://ada.example/cv)",
		fld(`HYPERLINK "https://www.ada.example/"`, "ada.example"): "ada.example",
		fld(`PAGE`, "3"):                         "3",
		fld(`HYPERLINK \l "_Toc1"`, "Education"): "Education",
	} {
		if got := r16cBody(t, `<w:p>`+body+`</w:p>`); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestR90PDFLinks(t *testing.T) {
	bin, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("no typst")
	}
	dir := t.TempDir()
	src, out := filepath.Join(dir, "a.typ"), filepath.Join(dir, "a.pdf")
	if err := os.WriteFile(src, []byte(`Ada Example #link("https://www.linkedin.com/in/ada-example")[LinkedIn] #link("https://github.com/ada")[github.com/ada] #link("mailto:ada@example.com")[ada\@example.com] #link("https://www.linkedin.com/in/ada-example")[again]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command(bin, "compile", src, out).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	data, _ := os.ReadFile(out)
	got, _, err := Extract(context.Background(), "cv.pdf", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"linkedin.com/in/ada-example", "github.com/ada", "ada@example.com"} {
		if strings.Count(got, s) != 1 {
			t.Errorf("%q is not in the text once: %q", s, got)
		}
	}
}
