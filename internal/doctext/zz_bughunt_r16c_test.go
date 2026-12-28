package doctext

import (
	"strings"
	"testing"
)

func r16cBody(t *testing.T, body string) string {
	t.Helper()
	s, err := docxBody(strings.NewReader(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><w:body>`+body+`</w:body></w:document>`), nil)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(s)
}

func TestBughuntR16CNoBreakHyphen(t *testing.T) {
	if got := r16cBody(t, `<w:p><w:r><w:t>2019</w:t><w:noBreakHyphen/><w:t>2023</w:t></w:r></w:p>`); got != "2019-2023" {
		t.Errorf("got %q", got)
	}
}

// Word stores a text box twice: for new readers and as a fallback.
func TestBughuntR16CTextBoxOnce(t *testing.T) {
	box := `<w:txbxContent><w:p><w:r><w:t>Deniz Example</w:t></w:r></w:p></w:txbxContent>`
	got := r16cBody(t, `<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps">`+box+`</mc:Choice><mc:Fallback>`+box+`</mc:Fallback></mc:AlternateContent></w:r></w:p>`)
	if n := strings.Count(got, "Deniz Example"); n != 1 {
		t.Errorf("text box read %d times: %q", n, got)
	}
}
