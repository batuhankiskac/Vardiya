package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// The first heading of many small sites is their logo.
func TestBughuntR31CLogoHeading(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	page := func(h1 string) string {
		return `<head><title>Nurse | Acme Hospital</title><meta property="og:site_name" content="Acme Hospital"></head><header><h1>` + h1 +
			`</h1></header><h2>Nurse</h2><p>` + strings.Repeat("Our hospital is looking for a nurse. ", 4) + `</p>`
	}
	f := webfetch.New(r28bSite{"/1": page("Acme Hospital"), "/2": page("Head Nurse"), "/tr/Acme/hemsire_75/": page("Hemşire")})
	for path, want := range map[string]string{"/1": "Nurse | Acme Hospital", "/2": "Head Nurse"} {
		if r, err := p.AddByURL(t.Context(), f, "https://acme.example.com"+path); err != nil || r.Title != want || r.Company != "Acme Hospital" {
			t.Errorf("%s: %+v %v, want %q", path, r, err, want)
		}
	}
	// A Youthall link as the site writes it is added from its page.
	r, err := p.AddEmailJob(t.Context(), f, emailimport.Candidate{URL: "https://www.youthall.com/tr/Acme/hemsire_75/?utm_source=mail"})
	if err != nil || !r.Fetched || r.Title != "Hemşire" {
		t.Errorf("Youthall: %+v %v", r, err)
	}
}
