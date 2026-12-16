package apply

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// TestSampleRender renders sample PDFs from a real profile copy:
//
//	VARDIYA_SAMPLE_PROFILE=/tmp/x/profile.yaml VARDIYA_SAMPLE_OUT=/tmp/x/out go test ./internal/apply -run SampleRender
//
// All bullets are used as written (no LLM). Skipped without the variables.
func TestSampleRender(t *testing.T) {
	src, out := os.Getenv("VARDIYA_SAMPLE_PROFILE"), os.Getenv("VARDIYA_SAMPLE_OUT")
	if src == "" || out == "" {
		t.Skip("VARDIYA_SAMPLE_PROFILE / VARDIYA_SAMPLE_OUT not set")
	}
	bin, err := typst.Find("")
	if err != nil {
		t.Skip("typst not installed")
	}
	p, err := (profile.File{Path: src}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	idx, order := FactIndex(p)
	var bullets []Bullet
	sel := Selection{FactIDs: order, Skills: []string{}}
	for _, id := range order {
		bullets = append(bullets, Bullet{FactID: id, Text: idx[id].Text})
	}
	for _, lang := range []string{"en", "tr"} {
		for _, tpl := range []string{"classic", "modern"} {
			cv := BuildCV(p, Application{Lang: lang, Template: tpl, Bullets: bullets, Selection: sel})
			res, err := bin.Render(context.Background(), cv, pdftext.Pages)
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(out, "cv-"+lang+"-"+tpl+".pdf")
			if err := os.WriteFile(name, res.PDF, 0o644); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s pages=%d size=%v density=%d", name, res.Pages, res.FontSize, res.Density)
		}
	}
}
