package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func TestR46CheckpointIsNoPosting(t *testing.T) {
	const li = "https://www.linkedin.com/jobs/view/4012345678/"
	wall := strings.Repeat("Complete the puzzle to continue. ", 20)
	for _, c := range [][2]string{ // title in the mail, heading of the wall
		{"Hemşire", "Security Verification"}, // control
		{"Security Officer", "Security Verification"},
		{"Güvenlik Görevlisi", "Güvenlik Doğrulaması"},
		{"Head of the Kitchen", "Sign in to see the job"},
	} {
		p, st := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: li, Title: c[0], Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		p.AddPage(t.Context(), li, `<html><head><title>`+c[1]+` | LinkedIn</title></head><body><main><h1>`+c[1]+`</h1><p>`+wall+`</p></main></body></html>`)
		if j, _ := st.GetJob(t.Context(), e.JobID); strings.Contains(j.DescriptionText, "puzzle") {
			t.Errorf("mail %q: the text of %q became the posting", c[0], c[1])
		}
	}
}

func TestR46BlockOfThePostingBefore(t *testing.T) {
	for _, c := range []struct {
		h1, ld, link string
		want         bool
	}{
		{"Satış Danışmanı", "Satış Danışmanı", "https://acme.com/ilan/1002", true},          // control
		{"Kıdemli Satış Danışmanı", "Satış Danışmanı", "https://acme.com/ilan/1001", false}, // control
		{"Satış Danışmanı - İzmir", "Satış Danışmanı", "https://acme.com/ilan/1001", false},
		{"Nurse, Night Shift", "Nurse", "https://acme.com/ilan/1001", false},
	} {
		jp := openPosting([]webfetch.JobPostingLD{{Title: c.ld, ApplyURL: c.link}}, "https://acme.com/ilan/1002", webfetch.PageMeta{H1: c.h1, Title: c.h1 + " | Acme"})
		if (jp != nil) != c.want {
			t.Errorf("%q with the block %q of %s: taken %v", c.h1, c.ld, c.link, jp != nil)
		}
	}
}
