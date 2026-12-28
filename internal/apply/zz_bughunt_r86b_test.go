package apply

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// Every word of the plain-text CV is in the PDF too, in both languages (passes today).
func TestBughuntR86BTextMatchesPDF(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip(err)
	}
	p := profile.New()
	p.Basics = profile.Basics{Name: "Şükrüye İclal Gülümsün Çağlayangil-Büyükkaraoğlanoğlu", Email: "sukruye_iclal@example.com", Phone: "+90 555 000 00 00", City: "Iğdır",
		Summary: "On yıl  yoğun\nbakımda çalıştım.", Links: []profile.Link{{URL: "https://www.linkedin.com/in/%C5%9F%C3%BCkr%C3%BCye/"}}}
	p.Experience = []profile.Experience{{ID: "exp.a", Company: "Örnek & Oğulları <Sağlık> #1", Role: "Hemşire *şef*", Start: "2012-01", End: "2020-05",
		Bullets: []profile.Bullet{{ID: "exp.a.b1", Text: "x"}, {ID: "exp.a.b2", Text: "y"}}}}
	p.Education = []profile.Education{{ID: "edu.a", School: "Iğdır Üniversitesi", Degree: "Lisans", Field: "Hemşirelik", Start: "2008", End: "2012", GPA: 3.4, GPAScale: 4}}
	p.Skills = []profile.SkillGroup{{Name: "Diğer", Items: []profile.Skill{{ID: "s.a", Name: "C#"}, {ID: "s.b", Name: "İğne_yapma"}}}}
	p.Languages = []profile.Language{{Language: "Türkçe", Level: "native"}, {Language: "Almanca", Level: "B1"}}
	profile.Normalize(p)
	for _, lang := range []string{"tr", "en"} {
		for _, tpl := range []string{"classic", "modern"} {
			app := Application{Lang: lang, Template: tpl, Bullets: []Bullet{{FactID: "exp.a.b1", Edited: true, Text: "Servisin %30'unu $5 bütçe ile \\ [kapattım] @ev `kod` _alt_ ~ 'tırnak' \"çift\" // yorum"},
				{FactID: "exp.a.b2", Text: "İĞDIR ılık şöyle – uzun—çizgi … 5 < 6 > 4 = eşit + artı - eksi"}}}
			cv := BuildCVAt(p, app, time.Now())
			res, err := bin.Render(context.Background(), cv, nil)
			if err != nil {
				t.Fatal(lang, tpl, err)
			}
			f := filepath.Join(t.TempDir(), "a.pdf")
			if err := os.WriteFile(f, res.PDF, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("pdftotext", "-layout", f, "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			flat := func(s string) string {
				return strings.ReplaceAll(strings.ToUpper(strings.Join(strings.Fields(s), "")), "İ", "I")
			}
			pdf := flat(string(out))
			for _, w := range strings.Fields(PlainTextCV(cv)) {
				if w != "|" && w != "-" && !strings.Contains(pdf, flat(strings.Trim(w, ",()"))) {
					t.Errorf("%s %s: %q is not in the PDF", lang, tpl, w)
				}
			}
			if t.Failed() {
				t.Log(string(out), PlainTextCV(cv))
			}
		}
	}
}
