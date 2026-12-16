package typst

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
)

// fixture is a fictional CV with Turkish letters, a long bullet list and
// every section kind.
func fixture(lang string) CV {
	h := HeadingsFor(lang)
	return CV{
		Lang: lang, Name: "Ayşe Çelik-Öztürk",
		Contact: []Contact{{Text: "ayse@example.com"}, {Text: "+90 555 000 00 00"}, {Text: "İstanbul"}, {Text: "github.com/ayse", URL: "https://github.com/ayse"}},
		Sections: []Section{
			{Heading: h.Education, Entries: []Entry{{Title: "Boğaziçi Üniversitesi", Subtitle: "Bilgisayar Mühendisliği", Dates: "09/2023 – Devam ediyor", Meta: "GNO 3.40/4"}}},
			{Heading: h.Experience, Entries: []Entry{{Title: "Yazılım Stajyeri", Subtitle: "Örnek A.Ş.", Dates: "07/2025 – 09/2025", Bullets: []string{"Go ile REST servisi geliştirdi ve PostgreSQL sorgularını hızlandırdı.", "ışık, şans, ğüzel, İstanbul, öğrenci karakterlerini içeren satır."}}}},
			{Heading: h.Projects, Entries: []Entry{{Title: "Webserv", Subtitle: "C++", Dates: "2024", Bullets: []string{"Wrote an HTTP/1.1 server in C++98."}}}},
			{Heading: h.Skills, Lines: []Line{{Label: "Languages", Text: "Go, Python, C++"}, {Label: "Tools", Text: "Docker, Git"}}},
			{Heading: h.Languages, Lines: []Line{{Text: "Türkçe (anadil), İngilizce (B2)"}}},
		},
	}
}

func TestFindMissing(t *testing.T) {
	_, err := Find("/definitely/not/here/typst")
	if err == nil || !strings.Contains(err.Error(), "brew install typst") || !strings.Contains(err.Error(), "winget") {
		t.Fatalf("want Turkish install hint, got %v", err)
	}
}

func TestRenderAndExtract(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	for _, lang := range []string{"en", "tr"} {
		// (dates must be separated from the title by a real space in the text layer)
		res, err := bin.Render(context.Background(), fixture(lang), pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		if res.Pages != 1 || len(res.PDF) < 1000 || string(res.PDF[:4]) != "%PDF" {
			t.Fatalf("%s: pages=%d len=%d", lang, res.Pages, len(res.PDF))
		}
		text, _, err := pdftext.Extract(context.Background(), res.PDF)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Ayşe Çelik-Öztürk", "ayse@example.com", "Boğaziçi Üniversitesi", "ışık, şans, ğüzel, İstanbul", HeadingsFor(lang).Skills, "PostgreSQL", "Bilgisayar Mühendisliği 09/2023", "Örnek A.Ş. 07/2025"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: extracted text lacks %q\n%s", lang, want, text)
			}
		}
	}
}

func TestPNG(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	imgs, res, err := bin.PNG(context.Background(), fixture("en"), 60, pdftext.Pages)
	if err != nil || len(imgs) != 1 || res.Pages != 1 {
		t.Fatalf("imgs=%d res=%+v err=%v", len(imgs), res, err)
	}
	if string(imgs[0][1:4]) != "PNG" {
		t.Fatal("not a PNG")
	}
}

func TestFitShrinksLongCV(t *testing.T) {
	bin, err := Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	cv := fixture("en")
	var bl []string
	for i := 0; i < 90; i++ {
		bl = append(bl, "Built and maintained a service that handles requests for the internal tools team every single day.")
	}
	cv.Sections[1].Entries[0].Bullets = bl
	res, err := bin.Render(context.Background(), cv, pdftext.Pages)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages < 2 || res.FontSize != fitSteps[len(fitSteps)-1].size || res.Density != -1 {
		t.Fatalf("overflow should end at the smallest size with pages>1: pages=%d size=%v", res.Pages, res.FontSize)
	}
}
