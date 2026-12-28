// file: internal/pipeline/zz_bughunt_r60a_test.go
package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const (
	r60aNurse = "Gece vardiyasında hasta bakımı yapacak hemşire arıyoruz. "
	r60aWall  = "Devam etmek için oturum açın, robot olmadığınızı doğrulayın. "
)

// r60aBare is a page whose title is not in a heading.
func r60aBare(title, text string) string {
	return `<head><title>` + title + `</title></head><main><p>` + strings.Repeat(text, 6) + `</p></main>`
}

// The first page sent was the login wall. The posting itself, sent after signing
// in, is refused for ever, and a job cannot be deleted.
func TestR60APostingAfterTheLoginWallIsRefused(t *testing.T) {
	for name, c := range map[string]struct{ link, first string }{
		"control: LinkedIn, the posting twice": {"https://www.linkedin.com/jobs/view/4012345678/", r59cPage("Servis Hemşiresi", r60aNurse)},
		"control: own site, wall first":        {"https://kariyer.acme.com/ilan/7", r59cPage("Oturum aç", r60aWall)},
		"LinkedIn, wall first":                 {"https://www.linkedin.com/jobs/view/4012345678/", r59cPage("Oturum aç", r60aWall)},
		"Indeed, robot check first":            {"https://tr.indeed.com/viewjob?jk=0123456789abcdef", r59cPage("Security Check", r60aWall)},
	} {
		t.Run(name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			if _, err := p.AddPage(t.Context(), c.link, c.first); err != nil {
				t.Fatal(err)
			}
			a, err := p.AddPage(t.Context(), c.link, r59cPage("Servis Hemşiresi", r60aNurse))
			if err != nil {
				t.Fatalf("the posting is refused: %v", err)
			}
			if j, err := st.GetJob(t.Context(), a.JobID); err != nil || !strings.Contains(j.DescriptionText, "hasta bakımı") {
				t.Errorf("stored: %q %.60q (%v)", j.Title, j.DescriptionText, err)
			}
		})
	}
}

// sameJob takes "Acme Kariyer" for a short form of "Hemşire | Acme Kariyer", so a
// wall titled with the name of the site still replaces the saved job.
func TestR60AWallNamedLikeTheSiteReplacesTheSavedJob(t *testing.T) {
	const link = "https://kariyer.acme.com/IlanDetay.aspx"
	for name, c := range map[string]struct{ saved, wall string }{
		"control: another title":         {r60aBare("Hemşire | Acme Kariyer", r60aNurse), r59cPage("Oturum aç", r60aWall)},
		"name of the site behind":        {r60aBare("Hemşire | Acme Kariyer", r60aNurse), r60aBare("Acme Kariyer", r60aWall)},
		"name of the site in front":      {r60aBare("Acme Kariyer - Hemşire", r60aNurse), r60aBare("Acme Kariyer", r60aWall)},
		"a title of two letters: \"QA\"": {r59cPage("QA", r60aNurse), r59cPage("Oturum aç", r60aWall)},
	} {
		t.Run(name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), link, c.saved)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(t.Context(), a.JobID, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			_, _ = p.AddPage(t.Context(), link, c.wall)
			if j, _ := st.GetJob(t.Context(), a.JobID); !strings.Contains(j.DescriptionText, "hasta bakımı") {
				t.Errorf("the saved job is now %q: %.70q", j.Title, j.DescriptionText)
			}
		})
	}
}
