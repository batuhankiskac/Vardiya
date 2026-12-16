package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

func TestATSOnRenderedFixture(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	p, _ := fixtureProfile(t)
	app := Application{Lang: "tr", Selection: Selection{FactIDs: []string{"exp.atolye.b1", "proj.webserv.b1"}, Skills: []string{}},
		Bullets: []Bullet{{FactID: "exp.atolye.b1", Text: "Go ile yazılmış REST servisine sayfalama ve filtreleme uç noktaları ekledi."}, {FactID: "proj.webserv.b1", Text: "C++98 ile HTTP/1.1 sunucusu yazdı."}}}
	cv := BuildCV(p, app)
	res, err := bin.Render(context.Background(), cv, pdftext.Pages)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := CheckPDF(context.Background(), res.PDF, cv, []string{"Go", "PostgreSQL", "Docker"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Checks {
		if !c.OK {
			t.Errorf("check %q failed: %s", c.Name, c.Detail)
		}
	}
	for _, want := range []string{"Ayşe Örnek", "ayse@example.com", "Deneyim", "Projeler", "Beceriler", "filtreleme uç noktaları"} {
		if !strings.Contains(rep.Text, want) {
			t.Errorf("extracted text lacks %q:\n%s", want, rep.Text)
		}
	}
}

func TestATSFromTextDetectsProblems(t *testing.T) {
	cv := typst.CV{Name: "Ayşe Örnek", Contact: []typst.Contact{{Text: "ayse@example.com"}},
		Sections: []typst.Section{{Heading: "Eğitim", Entries: []typst.Entry{{Title: "Örnek Üniversitesi"}}}, {Heading: "Deneyim", Entries: []typst.Entry{{Title: "Yaz Stajyeri"}}}}}
	// Garbled Turkish letters, headings swapped, e-mail missing.
	bad := "Ayse Ornek\nDeneyim\nYaz Stajyeri\nEgitim\nOrnek Universitesi\n" + strings.Repeat("x", 200)
	rep := ATSFromText(bad, "test", 1, cv, []string{"Go"})
	failed := map[string]bool{}
	for _, c := range rep.Checks {
		if !c.OK {
			failed[c.Name] = true
		}
	}
	for _, n := range []string{"E-posta okunuyor", "Türkçe karakterler korunuyor", "Anahtar beceriler okunuyor"} {
		if !failed[n] {
			t.Errorf("%q should fail: %+v", n, rep.Checks)
		}
	}
	if rep.OK {
		t.Fatal("report must not be OK")
	}
}

func TestKeywords(t *testing.T) {
	p, _ := fixtureProfile(t)
	j := modelJob("Go", "Docker", "Kubernetes", "Postgres")
	kws := Keywords(p, j, "Skills Go PostgreSQL")
	got := map[string]string{}
	for _, k := range kws {
		got[k.Term] = k.Status
	}
	want := map[string]string{"Go": KWShown, "Docker": KWHidden, "Kubernetes": KWMissing, "Postgres": KWShown}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (%v)", k, got[k], v, got)
		}
	}
	_ = profile.New
}
