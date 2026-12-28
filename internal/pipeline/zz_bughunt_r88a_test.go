package pipeline

import (
	"strings"
	"testing"
)

func TestR88AOnePostingSeveralBlocks(t *testing.T) {
	text := strings.Repeat("Experience in intensive care and night shifts is welcome in our house. ", 4)
	ld := func(title, city, url string) string {
		return `{"@context":"https://schema.org","@type":"JobPosting","title":"` + title + `","description":"` + text + `","url":"` + url + `","validThrough":"2027-02-01","hiringOrganization":{"name":"Klinikum Nord"},"jobLocation":{"address":{"addressLocality":"` + city + `","addressCountry":"DE"}}}`
	}
	page := func(h1, title, body string) string {
		h := ""
		if h1 != "" {
			h = "<h1>" + h1 + "</h1>"
		}
		return `<html><head><title>` + title + `</title><script type="application/ld+json">` + body + `</script></head><body>` + h + `<p>` + text + `</p></body></html>`
	}
	for _, c := range []struct{ name, html, title, company string }{
		{"control: two places, one title", page("Nurse", "Nurse | Klinikum Nord", "["+ld("Nurse", "Berlin", "")+","+ld("Nurse", "Hamburg", "")+"]"), "Nurse", "Klinikum Nord"},
		{"control: no title in the heading, one title", page("Join us", "Klinikum Nord", "["+ld("Nurse", "Berlin", "")+","+ld("Nurse", "Hamburg", "")+"]"), "Nurse", "Klinikum Nord"},
		{"place in the title", page("Nurse", "Nurse | Klinikum Nord", "["+ld("Nurse - Berlin", "Berlin", "")+","+ld("Nurse - Hamburg", "Hamburg", "")+"]"), "Nurse", "Klinikum Nord"},
		{"place in brackets", page("Nurse", "Nurse | Klinikum Nord", "["+ld("Nurse (Berlin)", "Berlin", "")+","+ld("Nurse (Hamburg)", "Hamburg", "")+"]"), "Nurse", "Klinikum Nord"},
		{"two languages, heading in one", page("Krankenpfleger", "Krankenpfleger", "["+ld("Krankenpfleger", "Berlin", "")+","+ld("Nurse", "Berlin", "")+"]"), "Krankenpfleger", "Klinikum Nord"},
		{"m/w/d beside", page("Krankenpfleger", "Karriere", "["+ld("Krankenpfleger (m/w/d)", "Berlin", "")+","+ld("Koch (m/w/d)", "Berlin", "")+"]"), "Krankenpfleger", "Klinikum Nord"},
		{"m/w/d in the heading", page("Krankenpfleger (m/w/d)", "Karriere", "["+ld("Krankenpfleger", "Berlin", "")+","+ld("Koch", "Berlin", "")+"]"), "Krankenpfleger", "Klinikum Nord"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			res, err := p.AddPage(t.Context(), "https://klinikum.example/jobs/77", c.html)
			if err != nil {
				t.Fatal(err)
			}
			j, _ := st.GetJob(t.Context(), res.JobID)
			if !strings.HasPrefix(j.Title, c.title) || j.Company != c.company || j.DeadlineAt == "" {
				t.Errorf("title %q company %q city %q deadline %q", j.Title, j.Company, j.City, j.DeadlineAt)
			}
		})
	}
}
