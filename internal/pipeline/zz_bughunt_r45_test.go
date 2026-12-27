package pipeline

import (
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"strings"
	"testing"
)

func TestR45MailJobGetsTextUnderOtherTitle(t *testing.T) {
	const li = "https://www.linkedin.com/jobs/view/4012345678/"
	for _, c := range [][2]string{ // title in the mail, heading of the page
		{"Hemşire", "Hemşire"}, // control
		{"Hemşire - Ankara", "Hemşire"},
		{"Hemşire, Acme Hastanesi", "Hemşire"},
		{"Senior Registered Nurse, Intens…", "Senior Registered Nurse, Intensive Care Unit"},
		{"Nurse & Midwife", "Nurse and Midwife"},
	} {
		p, st := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: li, Title: c[0], Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.AddPage(t.Context(), li, r42ld(c[1], li)+r43page(c[1])); err != nil {
			t.Fatal(err)
		}
		if j, _ := st.GetJob(t.Context(), e.JobID); !strings.Contains(j.DescriptionText, "hasta bakımı") {
			t.Errorf("mail %q, page %q: the text of the page was thrown away: %q", c[0], c[1], j.DescriptionText)
		}
	}
}
