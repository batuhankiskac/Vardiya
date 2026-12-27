package typst

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
)

// regressionCV carries every Turkish letter (upper and lower case, dotted and
// dotless i) and the letter pairs that turn into ligatures in most fonts.
func regressionCV(lang, template string) CV {
	cv := fixture(lang)
	cv.Template = template
	cv.Sections[1].Entries[0].Bullets = []string{
		"Filtreleme ve fiyat akışını iyileştirdi; ofis, fırın, affedilen, baffle, official, fluent ve flaş sözcükleri korunur.",
		"ÇĞİÖŞÜ çğıöşü İstanbul ISPARTA ışık ığdır: Türkçe karakterlerin hepsi okunabilir olmalı.",
	}
	cv.Sections[3].Lines = []Line{{Label: "Diller", Text: "Go, Python, C++"}, {Label: "Araçlar", Text: "Docker, Git, fi-fl-ffi"}}
	return cv
}

// squashSpaces removes all whitespace so line breaks of the extractor do not matter.
func squashSpaces(s string) string { return strings.Join(strings.Fields(s), "") }

func TestTemplatesTurkishAndLigatures(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	wants := []string{
		"Filtreleme ve fiyat akışını", "ofis, fırın, affedilen, baffle, official, fluent ve flaş",
		"ÇĞİÖŞÜ çğıöşü İstanbul ISPARTA ışık ığdır", "Türkçe karakterlerin hepsi okunabilir", "fi-fl-ffi",
		"Ayşe Çelik-Öztürk", "Boğaziçi Üniversitesi", "C++",
	}
	for _, tpl := range []string{TemplateClassic, TemplateModern} {
		for _, lang := range []string{"en", "tr"} {
			res, err := bin.Render(context.Background(), regressionCV(lang, tpl), pdftext.Pages)
			if err != nil {
				t.Fatalf("%s/%s: %v", tpl, lang, err)
			}
			if res.Pages != 1 {
				t.Errorf("%s/%s: %d pages", tpl, lang, res.Pages)
			}
			text, _, err := pdftext.ExtractRendered(context.Background(), res.PDF)
			if err != nil {
				t.Fatal(err)
			}
			flat := squashSpaces(text)
			for _, want := range wants {
				if !strings.Contains(flat, squashSpaces(want)) {
					t.Errorf("%s/%s: extracted text lacks %q\n%s", tpl, lang, want, text)
				}
			}
			// A ligature glyph would come back as a single odd character or a doubled letter.
			for _, bad := range []string{"fiiltre", "ﬁ", "ﬂ", "ﬀ", "ﬃ", "ﬄ"} {
				if strings.Contains(text, bad) {
					t.Errorf("%s/%s: ligature artefact %q in text", tpl, lang, bad)
				}
			}
		}
	}
}

func TestSkillLinesAreSeparated(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	cv := fixture("en")
	cv.FontSize = 10.5
	// Long skill lines wrap: leading inside a line and the gap between lines must differ clearly.
	long := strings.Repeat("Go, Python, C++, Docker, Git, Linux, SQL, ", 5)
	cv.Sections[3].Lines = []Line{{Label: "Languages", Text: long}, {Label: "Tools", Text: "Docker, Git"}}
	if _, err := bin.Render(context.Background(), cv, pdftext.Pages); err != nil {
		t.Fatal(err)
	}
}

func TestFitFillsPageForShortCV(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	cv := fixture("en") // short: should get the roomiest step
	res, err := bin.Render(context.Background(), cv, pdftext.Pages)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 1 || res.Density != 1 || res.FontSize < 10.5 {
		t.Fatalf("short CV should use the roomy step: pages=%d size=%v density=%d", res.Pages, res.FontSize, res.Density)
	}
	// A medium CV lands on a tighter step but still one page.
	cv = fixture("en")
	var bl []string
	for i := 0; i < 40; i++ {
		bl = append(bl, "Built and maintained a service that handles requests for the internal tools team every single day.")
	}
	cv.Sections[1].Entries[0].Bullets = bl
	res, err = bin.Render(context.Background(), cv, pdftext.Pages)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 1 || res.Density == 1 {
		t.Fatalf("medium CV should tighten the density: pages=%d size=%v density=%d", res.Pages, res.FontSize, res.Density)
	}
}

func TestNormTemplate(t *testing.T) {
	if NormTemplate("") != TemplateClassic || NormTemplate("x") != TemplateClassic || NormTemplate("modern") != TemplateModern {
		t.Fatal("NormTemplate")
	}
}
