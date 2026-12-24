package apply

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// TestLiveFlow runs the polish features against a real model, on COPIES of
// vardiya.db and profile.yaml in VARDIYA_LIVE_DIR (never the user's data):
// label translation, bullet strengthening, LinkedIn text, TR rephrase, and the
// resulting EN PDFs. It makes at most 5 model calls through the `claude` CLI.
func TestLiveFlow(t *testing.T) {
	dir := os.Getenv("VARDIYA_LIVE_DIR")
	if dir == "" {
		t.Skip("VARDIYA_LIVE_DIR not set")
	}
	ctx := context.Background()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := llm.NewManager(llm.NewDeps(st), llm.Keychain{})
	if err := mgr.SetRoute(ctx, llm.ClassQuality, llm.Route{ProviderID: "cli_claude", Model: "sonnet"}); err != nil {
		t.Fatal(err)
	}
	pf := profile.File{Path: filepath.Join(dir, "profile.yaml")}
	p, err := pf.Load()
	if err != nil {
		t.Fatal(err)
	}

	// 1. labels
	props, err := profile.ProposeLabels(ctx, mgr, p, "en", IsBuiltinTech)
	if err != nil {
		t.Fatal(err)
	}
	var edits []profile.LabelEdit
	for _, pr := range props {
		t.Logf("label %-32s %q -> %q", pr.Key, pr.Base, pr.Text)
		edits = append(edits, profile.LabelEdit{Key: pr.Key, Text: pr.Text})
	}
	profile.SetLabels(p, "en", edits)

	// 2. strengthen
	weak := profile.WeakBullets(p)
	t.Logf("weak bullets: %d", len(weak))
	qs := profile.ProposeQuestions(ctx, mgr, p, []string{"proj.webserv.b1"})
	t.Logf("questions: %v", qs)
	st1, err := profile.Strengthen(ctx, mgr, p, []profile.BulletAnswers{{ID: "proj.webserv.b1", Answers: []profile.QA{
		{Question: "Rolün?", Answer: "Tek başıma yazdım"},
		{Question: "Ölçek?", Answer: "Aynı anda 100 bağlantıyı yönetiyor"},
		{Question: "Sonuç?", Answer: "42 değerlendirmesinden 100 puan aldı"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range st1 {
		t.Logf("strengthened: %q flags=%v", s.Text, CheckFromAnswers(p, s.BulletID, s.Text, s.Evidence))
	}
	if _, err := profile.AddStrengthened(p, st1); err != nil {
		t.Fatal(err)
	}
	if _, err := pf.Save(p); err != nil {
		t.Fatal(err)
	}

	// 3. LinkedIn and TR rephrase on all bullets
	idx, order := FactIndex(p)
	var bullets []Bullet
	for _, id := range order {
		bullets = append(bullets, Bullet{FactID: id, Text: idx[id].Text})
	}
	g := &Generator{LLM: mgr}
	li, err := g.LinkedIn(ctx, p, "en", bullets)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("linkedin headline: %s\nabout: %s\nflags: %+v", li.Headline, li.About, li.Flags)
	sel := Selection{FactIDs: order}
	en, err := g.Rephrase(ctx, p, modelJob("C++", "Linux"), "en", sel)
	if err != nil {
		t.Fatal(err)
	}
	lx := NewLexicon(p)
	for _, b := range en {
		t.Logf("EN bullet %s: %s flags=%v", b.FactID, b.Text, BulletFlags(p, lx, b))
	}

	// 4. EN PDFs
	bin, err := typst.Find("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tpl := range []string{"classic", "modern"} {
		cv := BuildCV(p, Application{Lang: "en", Template: tpl, Bullets: en, Selection: Selection{FactIDs: order}})
		res, err := bin.Render(ctx, cv, pdftext.Pages)
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "cv-en-"+tpl+".pdf")
		_ = os.WriteFile(out, res.PDF, 0o644)
		t.Logf("%s pages=%d size=%v density=%d", out, res.Pages, res.FontSize, res.Density)
		if tpl == "classic" {
			t.Log(PlainTextCV(cv))
		}
	}
}
