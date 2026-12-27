package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
)

func TestR47LoginPageIsNoPosting(t *testing.T) {
	const li = "https://www.linkedin.com/jobs/view/4012345678/"
	wall := strings.Repeat("Complete the puzzle to continue. ", 20)
	for _, c := range [][2]string{ // title in the mail, heading of the wall
		{"Sistem Destek Uzmanı", "Join LinkedIn"}, // control
		{"IT - Sistem Destek Uzmanı", "Join LinkedIn"},
		{"QA | Test Engineer", "Join LinkedIn"},
		{"Hemşire", "Jobs | LinkedIn"},
	} {
		p, st := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: li, Title: c[0], Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		p.AddPage(t.Context(), li, `<html><head><title>`+c[1]+`</title></head><body><main><h1>`+c[1]+`</h1><p>`+wall+`</p></main></body></html>`)
		if j, _ := st.GetJob(t.Context(), e.JobID); strings.Contains(j.DescriptionText, "puzzle") {
			t.Errorf("mail %q: the text of %q became the posting", c[0], c[1])
		}
	}
}
