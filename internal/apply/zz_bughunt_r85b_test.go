package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// An address of the contact line that wraps is torn at its hyphen or slash: the
// reader and an ATS see "github.com/elif-" and, a line below, "ornekoglu".
func TestBughuntR85BContactLine(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	linkedin, github := profile.Link{URL: "https://www.linkedin.com/in/elif-ornekoglu"}, profile.Link{URL: "https://github.com/elif-ornekoglu"}
	for _, c := range []struct {
		name  string
		b     profile.Basics
		whole []string
	}{
		{"wraps in the last address", profile.Basics{Email: "elif.ornekoglu@example.com", Phone: "+90 555 000 00 01", City: "İzmir", Links: []profile.Link{linkedin, github}},
			[]string{"elif.ornekoglu@example.com", "+90 555 000 00 01", "linkedin.com/in/elif-ornekoglu", "github.com/elif-ornekoglu"}},
		{"control: one line", profile.Basics{Email: "elif.ornek@example.com", Phone: "+90 555 000 00 01", City: "İzmir", Links: []profile.Link{linkedin}},
			[]string{"elif.ornek@example.com | +90 555 000 00 01 | İzmir | linkedin.com/in/elif-ornekoglu"}},
		{"control: wraps between two items", profile.Basics{Email: "elif.ornekoglu@example.com", Phone: "+90 555 000 00 01", City: "Karşıyaka, İzmir", Links: []profile.Link{linkedin, github}},
			[]string{"linkedin.com/in/elif-ornekoglu", "github.com/elif-ornekoglu"}},
	} {
		for _, tpl := range []string{typst.TemplateClassic, typst.TemplateModern} {
			t.Run(c.name+"/"+tpl, func(t *testing.T) {
				c.b.Name = "Elif Örnekoğlu"
				p := &profile.Profile{Basics: c.b, Experience: []profile.Experience{{ID: "exp.a", Role: "Hemşire", Company: "Hastane", Start: "2019-03", Bullets: []profile.Bullet{{ID: "exp.a.b1", Text: "Hasta bakımı yaptı."}}}}}
				cv := BuildCV(p, Application{Lang: "tr", Template: tpl, Bullets: []Bullet{{FactID: "exp.a.b1", Text: "Hasta bakımı yaptı."}}})
				r, err := bin.Render(context.Background(), cv, pdftext.Pages)
				if err != nil {
					t.Fatal(err)
				}
				rep, err := CheckPDF(context.Background(), r.PDF, cv, nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, w := range c.whole {
					if !strings.Contains(rep.Text, w) {
						t.Errorf("%q is torn over two lines:\n%s", w, rep.Text[:min(len(rep.Text), 200)])
					}
				}
			})
		}
	}
}
