package webfetch

import (
	"strings"
	"testing"
)

const r31cText = "Hastanemizde çalışacak hemşire arıyoruz. Vardiyalı çalışma, servis ve yemek vardır. Başvurular 15 Ocak tarihine kadar alınır."

func TestBughuntR31CReadableText(t *testing.T) {
	page := func(body string) string {
		return "<html><head><title>Hemşire</title></head><body>" + body + "</body></html>"
	}
	for name, c := range map[string]struct {
		body, not string
	}{
		"ASP.NET puts the page into a form": {`<form method="post" action="./ilan.aspx?id=4" id="form1"><input type="hidden" name="__VIEWSTATE" value="x"><nav>MENU</nav><h1>Hemşire</h1><p>` + r31cText + `</p></form>`, "MENU"},
		"empty main":                        {`<main id="app"></main><div><h1>Hemşire</h1><p>` + r31cText + `</p></div>`, ""},
		"a teaser is the first article":     {`<article><p>Yeni şubemiz açıldı</p></article><div><h1>Hemşire</h1><p>` + r31cText + `</p></div>`, ""},
		"application form":                  {`<div><p>` + r31cText + `</p></div><form action="/apply"><label>NAME</label><input name="name"></form>`, "NAME"},
		"main with text":                    {`<main><p>` + r31cText + `</p></main><div>SIDEBAR</div>`, "SIDEBAR"},
	} {
		if _, got := ReadableText(page(c.body)); !strings.Contains(got, r31cText) || c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("%s: %q", name, got)
		}
	}
	// A closed posting beside other postings must not take their text.
	for _, frame := range []string{"main", "article"} {
		if _, got := ReadableText(page(`<` + frame + `><h1>Hemşire</h1><p>İlan kapandı</p></` + frame + `><div>` + r31cText + `</div>`)); got != "Hemşire\nİlan kapandı" {
			t.Errorf("closed posting in %s: %q", frame, got)
		}
	}
}
