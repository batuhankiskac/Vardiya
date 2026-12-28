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

// An address that is only a part of another one in the text is not shown there.
func TestR91APDFLinkInsideAnother(t *testing.T) {
	bin, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("no typst")
	}
	for _, c := range []struct{ name, src, want string }{
		{"control", `Ada Example, ada\@example.com #link("https://ada.dev")[Portfolio]`, "https://ada.dev"},
		{"own domain in the e-mail address", `Ada Example, ada\@ada.dev #link("https://ada.dev")[Portfolio]`, "https://ada.dev"},
		{"project before the account", `Ada Example #link("https://github.com/ada/shop")[Demo] #link("https://github.com/ada")[GitHub]`, "https://github.com/ada"},
	} {
		dir := t.TempDir()
		src, out := filepath.Join(dir, "a.typ"), filepath.Join(dir, "a.pdf")
		if err := os.WriteFile(src, []byte(c.src), 0o600); err != nil {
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
		found := false
		for _, l := range strings.Fields(got) {
			found = found || strings.TrimRight(l, "/") == c.want
		}
		if !found {
			t.Errorf("%s: %s is not in the text: %q", c.name, c.want, got)
		}
	}
}

// One link stored as two (part of it bold) had its address written into the word.
func TestR91ASplitHyperlink(t *testing.T) {
	const ns = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	h := func(runs ...string) string {
		return `<w:hyperlink r:id="a"><w:r><w:t xml:space="preserve">` + strings.Join(runs, `</w:t></w:r><w:r><w:t xml:space="preserve">`) + `</w:t></w:r></w:hyperlink>`
	}
	for _, c := range []struct{ name, body string }{
		{"control: two runs", h("Acme ", "Foods")},
		{"two links", h("Acme ") + h("Foods")},
		{"two links in a word", h("Acme F") + h("oods")},
	} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for n, s := range map[string]string{
			"word/document.xml":            `<w:document` + ns + `><w:body><w:p>` + c.body + `</w:p></w:body></w:document>`,
			"word/_rels/document.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="a" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://acme.example" TargetMode="External"/></Relationships>`,
		} {
			w, _ := z.Create(n)
			w.Write([]byte(s))
		}
		z.Close()
		got, _, err := Extract(context.Background(), "cv.docx", b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if got != "Acme Foods (https://acme.example)" {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
