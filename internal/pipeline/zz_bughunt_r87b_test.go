package pipeline

import (
	"strings"
	"testing"
)

// The careers page with several postings is none of them.
func TestBughuntR87BListIsNoPosting(t *testing.T) {
	text := strings.Repeat("Experience in intensive care and night shifts is welcome in our house. ", 4)
	ld := func(title, url string) string {
		return `{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","url":"` + url + `","hiringOrganization":{"name":"Acme"}}`
	}
	page := func(h1, body string) string {
		return `<html><head><title>` + h1 + ` | Acme</title><script type="application/ld+json">` + body + `</script></head><body><h1>` + h1 + `</h1><p>` + text + `</p></body></html>`
	}
	for name, c := range map[string]struct {
		html, not, want string
	}{
		"list, no addresses":           {page("Open positions", "["+ld("Nurse", "")+","+ld("Cook", "")+","+ld("Driver", "")+"]"), "Nurse", ""},
		"list, addresses on the ATS":   {page("Open positions", "["+ld("Nurse", "https://ats.example/1")+","+ld("Cook", "https://ats.example/2")+"]"), "Nurse", ""},
		"control: list, own addresses": {page("Open positions", "["+ld("Nurse", "https://acme.example/jobs/1")+","+ld("Cook", "https://acme.example/jobs/2")+"]"), "Nurse", ""},
		"control: one posting":         {page("Join us", ld("Nurse", "https://ats.example/1")), "", "Nurse"},
		"control: heading names it":    {page("Cook", "["+ld("Nurse", "")+","+ld("Cook", "")+"]"), "Nurse", "Cook"},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := setup(t, &fakeLLM{})
			res, err := p.AddPage(t.Context(), "https://acme.example/jobs", c.html)
			if err == nil && res.Title == c.not || c.want != "" && res.Title != c.want {
				t.Errorf("the page became the job %q (%v)", res.Title, err)
			}
		})
	}
}
