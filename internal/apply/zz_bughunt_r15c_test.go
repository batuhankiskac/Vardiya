package apply

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r15cProfile(t *testing.T, bullet, prefs string) *profile.Profile {
	t.Helper()
	p, err := profile.Parse(`
schema_version: 1
basics: {name: Deniz Örnek, email: deniz@example.com}
preferences: {` + prefs + `}
education:
  - {id: edu.x, school: Örnek Üniversitesi, field: Lojistik, start: "2024-09", end: "2028-06"}
experience:
  - id: exp.x
    company: Örnek Lojistik
    role: Depo Elemanı
    start: "2021-01"
    end: "2025-01"
    bullets:
      - {id: exp.x.b1, text: "` + bullet + `"}
`)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func r15cBullet(t *testing.T, master, text string) []Flag {
	p := r15cProfile(t, master, "role_categories: [operations-logistics]")
	return BulletFlags(p, NewLexicon(p), Bullet{FactID: "exp.x.b1", Text: text})
}

func TestBughuntR15CPercentWords(t *testing.T) {
	for _, c := range [][2]string{
		{"Hata oranını yüzde 40 azalttı.", "Reduced the error rate by 40%."},
		{"Hata oranını %40 azalttı.", "Reduced the error rate by 40 percent."},
		{"Hata oranını yüzde 40 azalttı.", "Hata oranını %40 azalttı."},
		{"Hata oranını %15-20 azalttı.", "Reduced the error rate by 15-20%."},
	} {
		if fl := r15cBullet(t, c[0], c[1]); hasErrors(fl) {
			t.Errorf("%q -> %q: %+v", c[0], c[1], fl)
		}
	}
	// control
	if fl := r15cBullet(t, "Hata oranını %40 azalttı.", "Reduced the error rate by 40%."); hasErrors(fl) {
		t.Errorf("control: %+v", fl)
	}
}

func TestBughuntR15CNumberWords(t *testing.T) {
	for _, c := range [][2]string{
		{"On kişilik ekipte çalıştı.", "Worked in a team of ten."},
		{"On iki kişilik ekipte çalıştı.", "Worked in a team of 12."},
		{"Günde yirmi beş sevkiyat hazırladı.", "Prepared 25 shipments a day."},
		{"Günde 25 sevkiyat hazırladı.", "Prepared twenty-five shipments a day."},
		{"Günde yüz sevkiyat hazırladı.", "Prepared 100 shipments a day."},
	} {
		if fl := r15cBullet(t, c[0], c[1]); hasErrors(fl) {
			t.Errorf("%q -> %q: %+v", c[0], c[1], fl)
		}
	}
}

func TestBughuntR15COrdinaryWordsAsTech(t *testing.T) {
	for _, s := range []string{
		"Planned deliveries and supported the rest of the team.",
		"Trained staff to react quickly to incidents.",
		"Helped new staff excel at order picking.",
	} {
		for _, f := range r15cBullet(t, "Teslimatları planladı ve ekibe destek oldu.", s) {
			if f.Kind == FlagTech {
				t.Errorf("%q: %+v", s, f)
			}
		}
	}
}

func TestBughuntR15CRnD(t *testing.T) {
	p := r15cProfile(t, "R&D ekibine numune hazırladı.", "role_categories: [software]")
	for _, f := range BulletFlags(p, NewLexicon(p), Bullet{FactID: "exp.x.b1", Text: "Prepared samples for the R&D team."}) {
		if f.Severity == SevError {
			t.Errorf("%+v", f)
		}
	}
}

func TestBughuntR15CLeadershipTranslation(t *testing.T) {
	for _, s := range []string{"Managed a team of 5.", "5 kişilik ekibi yönettim."} {
		for _, f := range r15cBullet(t, "5 kişilik ekibi yönetti.", s) {
			t.Errorf("%q: %+v", s, f)
		}
	}
}

var r15cJob = model.Job{Title: "Depo Stajyeri", Company: "Acme", EmploymentType: model.EmploymentInternship, DescriptionText: "Depo stajı."}

func TestBughuntR15CLetterAvailability(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	p := r15cProfile(t, "Sevkiyat hazırladı.", "internship_months_min: 3, internship_months_max: 6, earliest_start: \"2027-06\"")
	line := availabilityLine(p, r15cJob, now)
	if !strings.Contains(line, "3-6 months") {
		t.Fatalf("setup: %q", line)
	}
	fl := LetterFlags(p, r15cJob, Letter{Text: "June 2027 is my earliest start and I am available for 3-6 months.", FactIDs: []string{"exp.x.b1"}})
	if hasErrors(fl) {
		t.Errorf("prompt gave %q, letter flagged: %+v", line, fl)
	}
}

func TestBughuntR15CLetterExperienceYears(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	line := stageLine(p, model.Job{Title: "Depo Elemanı"}, now)
	if !strings.Contains(line, "about 4") {
		t.Fatalf("setup: %q", line)
	}
	fl := LetterFlags(p, model.Job{Title: "Depo Elemanı", Company: "Acme"}, Letter{Text: "I have about 4 years of work experience.", FactIDs: []string{"exp.x.b1"}})
	if hasErrors(fl) {
		t.Errorf("prompt gave %q, letter flagged: %+v", line, fl)
	}
}

func TestBughuntR15CLetterNote(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	l := Letter{Note: "Geçen yıl Bursa'daki 3 şubenizi gezdim.", Text: "Geçen yıl Bursa'daki 3 şubenizi gezdim.", FactIDs: []string{"exp.x.b1"}}
	if fl := LetterFlags(p, r15cJob, l); hasErrors(fl) {
		t.Errorf("the user's own note is called invented: %+v", fl)
	}
}

func TestBughuntR15CGreetings(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	for _, g := range []string{"Sayın Yetkili,", "Dear Sir or Madam,", "Sayın İnsan Kaynakları Departmanı,", "Sayın İlgili,"} {
		if fl := LetterFlags(p, r15cJob, Letter{Text: g, FactIDs: []string{"exp.x.b1"}}); hasErrors(fl) {
			t.Errorf("%q: %+v", g, fl)
		}
	}
}

func TestBughuntR15CAppliedTitle(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	j := model.Job{Title: "Lojistik Operasyon Sorumlusu", Company: "Acme"}
	for _, f := range LetterFlags(p, j, Letter{Text: "Acme'deki Lojistik Operasyon Sorumlusu pozisyonu için yazıyorum.", FactIDs: []string{"exp.x.b1"}}) {
		t.Errorf("%+v", f)
	}
}

func TestBughuntR15CEntailMissingVerdicts(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	f := &fakeRunner{answers: map[string]string{
		"apply_select":   `{"fact_ids":["exp.x.b1"],"skills":[],"rationale_tr":"x"}`,
		"apply_rephrase": `{"bullets":[{"fact_id":"exp.x.b1","text":"Prepared shipments and raised customer satisfaction."}]}`,
		"apply_entail":   `{"results":[]}`,
	}}
	g := &Generator{LLM: f, Entailment: true}
	_, bs, warns, err := g.GenerateCV(context.Background(), p, r15cJob, "en", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) == 0 && bs[0].Entail == nil && len(BulletFlags(p, NewLexicon(p), bs[0])) == 0 {
		t.Errorf("the bullet was never judged, and nothing says so: %+v", bs[0])
	}
}

func TestBughuntR15CBracketedIDs(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	if s := NormalizeSelection(p, []string{"[exp.x.b1]"}, nil); len(s.FactIDs) != 1 {
		t.Errorf("dropped: %+v", s)
	}
}

func TestBughuntR15CAnswerMissingKey(t *testing.T) {
	p := r15cProfile(t, "Sevkiyat hazırladı.", "")
	f := &fakeRunner{answers: map[string]string{"apply_answers": `{"answers":[]}`}}
	out, err := (&Generator{LLM: f}).Answers(context.Background(), p, r15cJob, "en", nil, Selection{})
	if err != nil {
		return
	}
	for _, a := range out {
		if a.Text == "" && a.Note == "" {
			t.Errorf("%s: empty and no reason given", a.Key)
		}
	}
}

func TestBughuntR15CPercentWordInvented(t *testing.T) {
	if fl := r15cBullet(t, "Günde 40 sevkiyat hazırladı.", "Prepared shipments and cut errors by 40 percent."); len(fl) == 0 {
		t.Error("an invented percentage passed: the profile has 40 shipments")
	}
}
