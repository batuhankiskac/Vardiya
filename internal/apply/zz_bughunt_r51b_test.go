// file: internal/apply/zz_bughunt_r51b_test.go
package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// The file the user sends to the employer carries a damaged name.
func TestR51PDFFileNameKeepsTheName(t *testing.T) {
	for _, c := range [][2]string{
		{"Ayşe Çelik-Öztürk", "ayse-celik-ozturk-cv-en.pdf"}, // control
		{"Éamon Ó Néill", "eamon-o-neill-cv-en.pdf"},         // control
		{"Zoë Müller", "zoe-muller-cv-en.pdf"},
		{"Łukasz Wójcik", "lukasz-wojcik-cv-en.pdf"},
		{"Søren Holm", "soren-holm-cv-en.pdf"},
		{"Ștefan Popa", "stefan-popa-cv-en.pdf"},
		{"Əli Məmmədov", "eli-memmedov-cv-en.pdf"},
		{"Nguyễn Anh", "nguyen-anh-cv-en.pdf"},
	} {
		if got := PDFFileName(c[0], "en"); got != c[1] {
			t.Errorf("%s: %s, want %s", c[0], got, c[1])
		}
	}
	if a, b := PDFFileName("Айгуль Иванова", "en"), PDFFileName("محمد الأحمد", "en"); a == "x-cv-en.pdf" || b == "x-cv-en.pdf" {
		t.Errorf("names in other scripts: %s, %s", a, b)
	}
}

// A minus sign at the start of a bullet is taken for a list marker.
func TestR51CleanLineKeepsMinus(t *testing.T) {
	for _, c := range [][2]string{
		{"- Hazırladım", "Hazırladım"},           // control
		{"• Hazırladım", "Hazırladım"},           // control
		{"-Hazırladım", "Hazırladım"},            // control
		{"– 18 kişilik ekip", "18 kişilik ekip"}, // control
		{"-18 °C depoda sevkiyat hazırladım", "-18 °C depoda sevkiyat hazırladım"},
		{"- -18 °C depoda sevkiyat hazırladım", "-18 °C depoda sevkiyat hazırladım"},
	} {
		if got := cleanLine(c[0]); got != c[1] {
			t.Errorf("%q: %q, want %q", c[0], got, c[1])
		}
	}
}

// Characters printed as boxes pass "no garbled characters" (rest of AP-69).
func TestR51BoxesAreReported(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	for _, c := range []struct {
		text string
		ok   bool
	}{
		{"Cared for patients", true},       // control
		{"➢ Cared for patients ✓ ☎", true}, // control: drawn
		{"📱 Cared for patients", false},    // control
		{"⁃ Cared for patients", false},
		{"✖ Cared for patients", false},
		{"➕ Cared for patients", false},
		{"Translated নাসরিন for patients", false},
		{"Translated செல்வி for patients", false},
		{"Translated አበበ for patients", false},
	} {
		cv := typst.CV{Lang: "en", Name: "Ayse Demir", Contact: []typst.Contact{{Text: "a@example.com"}}, Sections: []typst.Section{{Heading: "Experience",
			Entries: []typst.Entry{{Title: "Nurse", Subtitle: "City Hospital", Dates: "01/2020 – Present", Bullets: []string{c.text,
				"Wrote the daily reports of the ward for the doctors, the families and the management of the hospital, and kept the stock of the ward."}}}}}}
		res, err := bin.Render(context.Background(), cv, pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		r, err := CheckPDF(context.Background(), res.PDF, cv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.OK != c.ok {
			t.Errorf("%q: report OK = %v, want %v", c.text, r.OK, c.ok)
		}
	}
}
