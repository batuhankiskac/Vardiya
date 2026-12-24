package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

const bilingualProfile = `
schema_version: 1
basics: {name: Ayşe Örnek, email: ayse@example.com}
education:
  - {id: edu.a, school: Örnek Üniversitesi, school_en: Example University, degree: Lisans, field: Bilgisayar Mühendisliği, field_en: Computer Engineering, start: "2023-09"}
experience:
  - id: exp.a
    company: Serbest çalışma
    company_en: Freelance
    role: Web geliştirici
    role_en: Web Developer
    bullets:
      - {id: exp.a.b1, text: Next.js ile müşteri sitesi kurdu., tech: [Next.js]}
projects:
  - {id: proj.a, name: AI ajan araçlarıyla geliştirme, name_en: Development with AI agent tools, tech: [Python]}
skills:
  - name: Araçlar ve alanlar
    name_en: Tools and areas
    items:
      - {id: skill.ai, name: AI kodlama ajanları, name_en: AI coding agents}
      - {id: skill.py, name: Python}
certifications:
  - {id: cert.a, name: Yapay zekâ sertifikası, name_en: AI certificate}
`

func bilingual(t *testing.T) *profile.Profile {
	t.Helper()
	p, err := profile.Parse(bilingualProfile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildCVPicksLanguageVariants(t *testing.T) {
	p := bilingual(t)
	app := Application{Lang: "en", Bullets: []Bullet{{FactID: "exp.a.b1", Text: "Built client sites with Next.js."}}, Selection: Selection{FactIDs: []string{"exp.a.b1", "proj.a", "cert.a"}, Skills: []string{}}}
	en := CVText(BuildCV(p, app))
	for _, want := range []string{"Example University", "Computer Engineering", "Web Developer", "Freelance", "Development with AI agent tools", "Tools and areas", "AI coding agents", "AI certificate"} {
		if !strings.Contains(en, want) {
			t.Errorf("EN CV lacks %q:\n%s", want, en)
		}
	}
	for _, bad := range []string{"Bilgisayar", "Serbest", "Web geliştirici", "kodlama ajanları", "Araçlar"} {
		if strings.Contains(en, bad) {
			t.Errorf("EN CV still has Turkish %q:\n%s", bad, en)
		}
	}
	app.Lang = "tr"
	tr := CVText(BuildCV(p, app))
	for _, want := range []string{"Örnek Üniversitesi", "Bilgisayar Mühendisliği", "Web geliştirici", "Serbest çalışma", "AI kodlama ajanları", "Araçlar ve alanlar"} {
		if !strings.Contains(tr, want) {
			t.Errorf("TR CV lacks %q:\n%s", want, tr)
		}
	}
}

func TestConfirmedTranslationIsTheSameFact(t *testing.T) {
	p := bilingual(t)
	lx := NewLexicon(p)
	// "Example University" and "Freelance" are capitalised names that only exist
	// as confirmed translations; they must not read as invented.
	text := "Built client sites as a Freelance Web Developer while studying Computer Engineering at Example University."
	fl := Check(lx, text, corpusFor(p, []string{"exp.a.b1"}, nil))
	for _, f := range fl {
		if f.Severity == SevError {
			t.Errorf("confirmed translation flagged: %+v", f)
		}
	}
	// Without the variants, plain dictionary translations of the Turkish labels
	// are still accepted (terms.go) but a real invention stays an error.
	q := bilingual(t)
	q.Education[0].SchoolEN, q.Experience[0].CompanyEN, q.Experience[0].RoleEN, q.Education[0].FieldEN = "", "", "", ""
	if !hasErrors(Check(NewLexicon(q), "Worked at Trendyol as a Freelance Web Developer.", corpusFor(q, []string{"exp.a.b1"}, nil))) {
		t.Error("unconfirmed names must still be flagged")
	}
	// Skill name variants are synonyms for the tech detector.
	if g1, g2 := lx.groupOf("ai kodlama ajanlari"), lx.groupOf("ai coding agents"); g1 != g2 {
		t.Errorf("skill variants should share a synonym group: %s %s", g1, g2)
	}
}

func TestUntranslatedWarning(t *testing.T) {
	p := bilingual(t)
	if n := untranslated(p, "en"); n != 0 {
		t.Fatalf("all labels have EN variants (Python is tech): %d", n)
	}
	if n := untranslated(p, "tr"); n == 0 {
		t.Fatal("TR variants are missing")
	}
	// Turkish CVs use the base labels; the warning still counts the missing TR variants only for the TR list (informational).
}

func TestPlainTextCV(t *testing.T) {
	p := bilingual(t)
	app := Application{Lang: "tr", Bullets: []Bullet{{FactID: "exp.a.b1", Text: "Next.js ile müşteri sitesi kurdu."}}, Selection: Selection{FactIDs: []string{"exp.a.b1"}}}
	txt := PlainTextCV(BuildCV(p, app))
	for _, want := range []string{"Ayşe Örnek", "EĞİTİM", "DENEYİM", "Web geliştirici, Serbest çalışma", "- Next.js ile müşteri sitesi kurdu.", "Araçlar ve alanlar: "} {
		if !strings.Contains(txt, want) {
			t.Errorf("plain text lacks %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "#") || strings.Contains(txt, "*") {
		t.Errorf("plain text must have no markup:\n%s", txt)
	}
}

func TestLinkedInGrounded(t *testing.T) {
	p := bilingual(t)
	r := &fakeRunner{answers: map[string]string{"apply_linkedin": `{"headline":"Computer Engineering student | Next.js | Web development","about":"I study Computer Engineering at Example University and build client websites with Next.js as a freelance web developer. I have worked on sites for clients and I keep learning how to ship them well. I am looking for a software internship where I can work on web products and grow with a team of engineers who care about quality and maintainable code.","fact_ids":["edu.a","exp.a.b1","made.up"]}`}}
	g := &Generator{LLM: r}
	res, err := g.LinkedIn(context.Background(), p, "en", []Bullet{{FactID: "exp.a.b1", Text: "Built client sites with Next.js."}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FactIDs) != 2 {
		t.Fatalf("unknown fact ids must be dropped: %v", res.FactIDs)
	}
	if hasErrors(res.Flags) {
		t.Fatalf("grounded text flagged: %+v", res.Flags)
	}
	bad := res
	bad.About += " I increased revenue by 45% using Kubernetes."
	if !hasErrors(LinkedInFlags(p, bad, res.FactIDs)) {
		t.Fatal("invented number / employer / tech must be flagged")
	}
	if !strings.Contains(r.users["apply_linkedin"], "[exp.a.b1] Built client sites") {
		t.Fatalf("facts missing from prompt:\n%s", r.users["apply_linkedin"])
	}
}

func TestCheckFromAnswers(t *testing.T) {
	p := bilingual(t)
	ev := "Ölçek? → 4 müşteri sitesi | Sonuç? → sayfa hızı 90 puana çıktı"
	if fl := CheckFromAnswers(p, "exp.a.b1", "4 müşteri sitesini Next.js ile kurdu; sayfa hızını 90 puana çıkardı.", ev); hasErrors(fl) {
		t.Fatalf("answers should ground the numbers: %+v", fl)
	}
	if fl := CheckFromAnswers(p, "exp.a.b1", "4 müşteri sitesini kurdu ve trafiği %300 artırdı.", ev); !hasErrors(fl) {
		t.Fatal("a number outside the answers must be an error")
	}
}
