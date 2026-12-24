package apply

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

func cashier() *profile.Profile {
	p := &profile.Profile{
		Experience: []profile.Experience{
			{Company: "Örnek Market", Role: "Mağaza Müdürü", Type: "full_time", Start: "2020-02", Bullets: []profile.Bullet{{Text: "Haftalık stok sayımını yaptı."}}},
			{Company: "Deneme Giyim", Role: "Kasiyer", Type: "full_time", Start: "2016-05", End: "2020-01"},
		},
		Certifications: []profile.Certification{{Name: "Hijyen belgesi", Date: "2021"}},
	}
	profile.Normalize(p)
	return p
}

// A job without bullets that the model did not list was missing on the CV. The
// editor offers bullets only, so nobody was told and it could not be added.
func TestBughuntR34BJobWithoutBulletsStays(t *testing.T) {
	p := cashier()
	bare := p.Experience[1].ID
	for name, ids := range map[string]string{"left out": `"` + p.Experience[0].Bullets[0].ID + `"`, "listed": `"` + bare + `","` + p.Experience[0].Bullets[0].ID + `"`} {
		g := &Generator{LLM: &fakeRunner{answers: map[string]string{"apply_select": `{"fact_ids":[` + ids + `],"skills":[],"rationale_tr":""}`}}}
		sel, err := g.Select(context.Background(), p, model.Job{Title: "Kasiyer"})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, id := range sel.FactIDs {
			if id == bare {
				n++
			}
		}
		if n != 1 || len(sel.Dropped) != 0 {
			t.Errorf("%s: %+v", name, sel)
		}
		app := Application{Lang: "tr", Selection: sel, Bullets: []Bullet{{FactID: p.Experience[0].Bullets[0].ID, Text: "Stok saydı."}}}
		if text := PlainTextCV(BuildCV(p, app)); !strings.Contains(text, "Kasiyer, Deneme Giyim (05/2016 – 01/2020)") {
			t.Errorf("%s: the CV lacks the job:\n%s", name, text)
		}
	}
}

type letterRunner struct{ prompt string }

func (r *letterRunner) Run(_ context.Context, _ llm.Task, req llm.Request) (llm.Response, error) {
	r.prompt = req.User
	return llm.Response{JSON: []byte(`{"text":"` + strings.Repeat("kelime ", 50) + `","fact_ids":[]}`)}, nil
}

// The letter is told to name the last job but did not get the jobs without bullets.
func TestBughuntR34BLetterKnowsBareJobs(t *testing.T) {
	p := cashier()
	r := &letterRunner{}
	sel := Selection{FactIDs: []string{p.Experience[1].ID, p.Certifications[0].ID, "exp.gone"}}
	if _, err := (&Generator{LLM: r}).Letter(context.Background(), p, model.Job{Title: "Kasiyer"}, "tr", nil, sel, ""); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[" + p.Experience[1].ID + "] Kasiyer @ Deneme Giyim", "Hijyen belgesi"} {
		if !strings.Contains(r.prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, r.prompt)
		}
	}
	if strings.Contains(r.prompt, "exp.gone") {
		t.Error("an unknown fact is in the prompt")
	}
}

// Without a position the entry began with a comma: ", Deneme Giyim".
func TestBughuntR34BJobWithoutPosition(t *testing.T) {
	p := cashier()
	p.Experience[1].Role = ""
	cv := BuildCV(p, Application{Lang: "en", Selection: Selection{FactIDs: []string{p.Experience[1].ID}}})
	if text := PlainTextCV(cv); !strings.Contains(text, "\nDeneme Giyim (05/2016 – 01/2020)") {
		t.Errorf("CV:\n%s", text)
	}
	if idx, _ := FactIndex(p); idx[p.Experience[1].ID].Item != "Deneme Giyim" || idx[p.Experience[0].ID].Item != "Mağaza Müdürü @ Örnek Market" {
		t.Errorf("items: %+v", idx)
	}
	for _, f := range profile.Facts(p) {
		if strings.HasPrefix(f.Text, " @") {
			t.Errorf("fact %q", f.Text)
		}
	}
}

// German and Arabic were "Programming Languages" on the English CV of a guide.
func TestBughuntR34BLanguageSkillGroup(t *testing.T) {
	for in, want := range map[string]string{"Diller": "Languages", "Programlama Dilleri": "Programming Languages", "Araçlar": "Tools"} {
		if got := skillGroupLabel(in, "en"); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	if got := skillGroupLabel("Diller", "tr"); got != "Diller" {
		t.Errorf("tr: %q", got)
	}
}

// The page showed empty boxes while the check said that every character is fine.
func TestBughuntR34BBoxesOnThePage(t *testing.T) {
	check := func(text string) (bool, string) {
		cv := typst.CV{Name: "Ayşe Yılmaz", Summary: text}
		r := ATSFromText(CVText(cv), "test", 1, cv, nil)
		i := slices.IndexFunc(r.Checks, func(c ATSCheck) bool { return strings.Contains(c.Name, "Bozuk") || strings.Contains(c.Name, "arbled") })
		return r.Checks[i].OK, r.Checks[i].Detail
	}
	for _, s := range []string{"📍 İzmir", "\uf0b7 Stok saydı", "王", "✅ Hijyen"} {
		if ok, detail := check(s); ok || !strings.Contains(s, detail) {
			t.Errorf("%q: ok=%v detail=%q", s, ok, detail)
		}
	}
	for _, s := range []string{"₺45.000 – €900, %40 ≥ 5 → ✓ ★ • “ğüşıöç”", "Жанна Ελένη عربي ə ł"} {
		if ok, detail := check(s); !ok {
			t.Errorf("%q flagged: %q", s, detail)
		}
	}
}

// The characters above, with the real program where it is installed.
func TestBughuntR34BRendersWithoutPosition(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	p := cashier()
	p.Experience[1].Role = ""
	cv := BuildCVAt(p, Application{Lang: "tr", Selection: Selection{FactIDs: []string{p.Experience[1].ID}}}, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	res, err := bin.Render(context.Background(), cv, pdftext.Pages)
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := pdftext.Extract(context.Background(), res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, ", Deneme") {
		t.Errorf("text:\n%s", text)
	}
}
