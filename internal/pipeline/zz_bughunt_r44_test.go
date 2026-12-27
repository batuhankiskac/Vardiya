package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
)

func TestR44MailTitleLost(t *testing.T) {
	const li = "https://www.linkedin.com/jobs/view/4012345678/"
	for name, html := range map[string]string{
		"login wall": r43page("Join LinkedIn"),
		"no heading": `<html><head><title>Hemşire | Acme Hastanesi | LinkedIn</title></head><body><main><p>` + strings.Repeat("Gece vardiyasında hasta bakımı. ", 20) + `</p></main></body></html>`,
	} {
		p, st := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: li, Title: "Hemşire", Company: "Acme Hastanesi"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.AddPage(t.Context(), li, html); err != nil {
			t.Fatal(err)
		}
		if j, _ := st.GetJob(t.Context(), e.JobID); j.Title != "Hemşire" {
			t.Errorf("%s: the job from the mail is now called %q", name, j.Title)
		}
	}
}

func TestR44Wrapped(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	e, _ := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: "https://www.linkedin.com/jobs/view/4012345678/", Title: "Hemşire", Company: "Acme"})
	r, err := p.AddPage(t.Context(), "https://careers.other.com/ilan/7?r=https%3A%2F%2Fwww.linkedin.com%2Fjobs%2Fview%2F4012345678%2F", r43page("Aşçı"))
	if err != nil || r.JobID == e.JobID {
		t.Errorf("overwrote %+v %v", r, err)
	}
}

func TestR44StaleBlockShorterTitle(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	html := r42ld("Nurse", "https://jobs.example.com/ilan/1") + `<main><h1>Senior Nurse</h1><p>` + strings.Repeat("Leads the ward of ten people. ", 12) + `</p></main>`
	r, err := p.AddPage(t.Context(), "https://jobs.example.com/ilan/2", html)
	if err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(t.Context(), r.JobID); j.Title != "Senior Nurse" || !strings.Contains(j.DescriptionText, "Leads the ward") {
		t.Errorf("stored %q: %.60q", j.Title, j.DescriptionText)
	}
}
