package pipeline

import (
	"strings"
	"testing"
)

// The first page sent from a big job site was a wall whose title noPosting does not
// know. The posting itself has no JSON-LD (LinkedIn when signed in) and is refused now.
func TestR62APostingAfterAnUnknownWall(t *testing.T) {
	const linkedIn = "https://www.linkedin.com/jobs/view/4012345678/"
	const indeed = "https://tr.indeed.com/viewjob?jk=0123456789abcdef"
	page := func(h1, title, text string) string {
		return `<head><title>` + title + `</title></head><main><h1>` + h1 + `</h1><p>` + strings.Repeat(text, 6) + `</p></main>`
	}
	for _, c := range []struct{ name, link, wall string }{
		{"control: Sign in", linkedIn, "Sign in"},
		{"control: another site", "https://www.acme.com.tr/kariyer/ilan", "Verify you are human"},
		{"Verify you are human", indeed, "Verify you are human"},
		{"Welcome back", linkedIn, "Welcome back"},
		{"Tekrar hoş geldiniz", linkedIn, "Tekrar hoş geldiniz"},
		{"the list beside the posting", linkedIn, "Top job picks for you"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), c.link, page(c.wall, c.wall, r60aWall))
			if err != nil {
				t.Fatal(err)
			}
			b, err := p.AddPage(t.Context(), c.link, page("Servis Hemşiresi", "Servis Hemşiresi | Acme", r60aNurse))
			if err != nil {
				t.Fatalf("the posting is refused because of %q: %v", c.wall, err)
			}
			if j, _ := st.GetJob(t.Context(), b.JobID); !strings.Contains(j.DescriptionText, "hasta bakımı") {
				t.Errorf("job %d (first %d) is still %q", b.JobID, a.JobID, j.Title)
			}
		})
	}
}
