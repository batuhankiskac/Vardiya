package pipeline

import (
	"strings"
	"testing"
)

// A page sent from the browser becomes the same job as its pasted address,
// and nothing is downloaded for it.
func TestAddPage(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	const link = "https://acme.example.com/ilan/7"
	page := `<head><title>Servis Hemşiresi</title><meta property="og:site_name" content="Acme Hastanesi"></head><h1>Servis Hemşiresi</h1><p>` +
		strings.Repeat("Hastanemize servis hemşiresi arıyoruz. ", 5) + `</p>`
	first, err := p.AddPage(t.Context(), link+"?utm_source=x", page)
	if err != nil || !first.Created || first.Title != "Servis Hemşiresi" || first.Company != "Acme Hastanesi" {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := p.AddPage(t.Context(), link, page)
	if err != nil || again.Created || again.JobID != first.JobID {
		t.Errorf("again: %+v %v", again, err)
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", ""} {
		if _, err := p.AddPage(t.Context(), bad, page); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := p.AddPage(t.Context(), link+"8", "<p>kısa</p>"); err == nil {
		t.Error("a page without a posting was accepted")
	}
}
