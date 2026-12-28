package pdftext

import (
	"context"
	"strings"
	"testing"
)

// What the fields of a form add to the text, and what they do not.
func TestR88FormFields(t *testing.T) {
	t.Setenv("PATH", "")
	read := func(annots ...string) string {
		objs := []string{
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"",
			r88bStream("", "BT /F1 11 Tf 40 700 Td (Work experience) Tj ET"),
			"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		}
		objs[2] = "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> /Annots [" + strings.Join(annots, " ") + "] >>"
		text, _, err := Extract(context.Background(), r88bPDF(objs...))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(text), " ")
	}
	const w = "<< /Subtype /Widget /Rect [40 620 400 640] "
	for name, c := range map[string]struct{ annot, want string }{
		"value without a drawing": {w + "/FT /Tx /V (Nurse) >>", "Work experience Nurse"},
		"value of the parent":     {w + "/Parent << /FT /Tx /V (Nurse) >> >>", "Work experience Nurse"},
		"choice":                  {w + "/FT /Ch /V (Izmir) >>", "Work experience Izmir"},
		"empty field":             {w + "/FT /Tx >>", "Work experience"},
		"button":                  {w + "/FT /Btn /V (Yes) >>", "Work experience"},
		"password":                {w + "/FT /Tx /Ff 8192 /V (secret) >>", "Work experience"},
		"hidden":                  {w + "/FT /Tx /F 2 /V (Nurse) >>", "Work experience"},
		"note on the page":        {"<< /Subtype /FreeText /Rect [1 1 9 9] /Contents (Nurse) >>", "Work experience Nurse"},
		"comment":                 {"<< /Subtype /Text /Rect [1 1 9 9] /Contents (Nurse) >>", "Work experience"},
		"link":                    {"<< /Subtype /Link /Rect [1 1 9 9] /Contents (Nurse) >>", "Work experience"},
		"damaged":                 {"12", "Work experience"},
	} {
		if got := read(c.annot); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := read(w+"/FT /Tx /V (Nurse) >>", w+"/FT /Tx /V (Cook) >>"); got != "Work experience Nurse Cook" {
		t.Errorf("two fields: %q", got)
	}
}
