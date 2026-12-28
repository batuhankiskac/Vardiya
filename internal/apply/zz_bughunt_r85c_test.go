package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// An address wider than the line still breaks: whole, it would run off the page.
func TestR85WideContact(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	long := "https://example.com/" + strings.Repeat("elif-ornekoglu-", 14) + "end"
	for _, tpl := range []string{typst.TemplateClassic, typst.TemplateModern} {
		p := &profile.Profile{Basics: profile.Basics{Name: "Elif", Email: "a@example.com", Links: []profile.Link{{URL: long}}},
			Experience: []profile.Experience{{ID: "exp.a", Role: "Hemşire", Company: "Hastane", Start: "2019-03", Bullets: []profile.Bullet{{ID: "exp.a.b1", Text: "Hasta bakımı yaptı."}}}}}
		cv := BuildCV(p, Application{Lang: "tr", Template: tpl, Bullets: []Bullet{{FactID: "exp.a.b1", Text: "Hasta bakımı yaptı."}}})
		r, err := bin.Render(context.Background(), cv, pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := CheckPDF(context.Background(), r.PDF, cv, nil)
		if err != nil {
			t.Fatal(err)
		}
		lines := 0
		for _, l := range strings.Split(rep.Text, "\n") {
			if strings.Contains(l, "ornekoglu-") {
				lines++
			}
		}
		if lines < 2 {
			t.Errorf("%s: the address stands on %d line(s):\n%s", tpl, lines, rep.Text[:300])
		}
	}
}
