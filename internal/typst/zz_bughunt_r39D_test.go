package typst

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
)

// An employer written in Arabic pulled the start year out of the dates: "—
// 2020 <Arabic name> – Present".
func TestBughuntR39DDatesAfterRightToLeftName(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	for _, look := range []string{"classic", "modern"} {
		cv := fixture("en")
		cv.Template = look
		cv.Sections[1].Entries = []Entry{{Title: "Nurse", Subtitle: "مستشفى دمشق", Dates: "2020 – Present"}}
		res, err := bin.Render(context.Background(), cv, pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		text, _, err := pdftext.ExtractRendered(context.Background(), res.PDF)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, "2020 – Present") {
			t.Errorf("%s: the dates are torn apart:\n%s", look, text)
		}
	}
}
