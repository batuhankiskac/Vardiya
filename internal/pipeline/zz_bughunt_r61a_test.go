// file: internal/pipeline/zz_bughunt_r61a_test.go
package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A login wall whose title is not in reNoPosting replaces the posting stored from a
// big job site, as long as the job is new. Before the diff it was refused.
func TestR61AWallReplacesANewJobOfABigSite(t *testing.T) {
	const linkedIn, kariyer = "https://www.linkedin.com/jobs/view/4012345678/", "https://www.kariyer.net/is-ilani/acme-hemsire-4012345"
	page := func(h1, title, text string) string {
		return `<head><title>` + title + `</title></head><main><h1>` + h1 + `</h1><p>` + strings.Repeat(text, 6) + `</p></main>`
	}
	for _, c := range []struct{ name, link, h1, title string }{
		{"control: Sign in", linkedIn, "Sign in", "Sign in | LinkedIn"},
		{"Join LinkedIn", linkedIn, "Join LinkedIn", "Sign Up | LinkedIn"},
		{"LinkedIn Login", linkedIn, "LinkedIn Login", "LinkedIn Login, Sign in | LinkedIn"},
		{"Üye Ol", linkedIn, "Üye Ol", "Üye Ol | LinkedIn"},
		{"taken down", kariyer, "Bu ilan yayından kaldırıldı", "Kariyer.net"},
		{"Indeed check", "https://tr.indeed.com/viewjob?jk=0123456789abcdef", "Additional Verification Required", "Just a moment..."},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), c.link, page("Servis Hemşiresi", "Servis Hemşiresi | Acme", r60aNurse))
			if err != nil {
				t.Fatal(err)
			}
			_, _ = p.AddPage(t.Context(), c.link, page(c.h1, c.title, r60aWall))
			if j, _ := st.GetJob(t.Context(), a.JobID); !strings.Contains(j.DescriptionText, "hasta bakımı") {
				t.Errorf("the stored posting is now %q: %.60q", j.Title, j.DescriptionText)
			}
		})
	}
}

// withoutSite compares parts of words: "Mühendis" is in "acmemuhendislik.com.tr".
// Nothing is left of the title, and the edited posting becomes a second job.
func TestR61ATitleInsideTheHostName(t *testing.T) {
	for _, c := range []struct{ name, link, title, edited string }{
		{"control: another host", "https://www.acme.com.tr/kariyer/ilan", "Mühendis", "Mühendis - Gebze"},
		{"control: more than the name", "https://www.acmemuhendislik.com.tr/kariyer/ilan", "Saha Mühendisi", "Saha Mühendisi - Gebze"},
		{"mühendislik", "https://www.acmemuhendislik.com.tr/kariyer/ilan", "Mühendis", "Mühendis - Gebze"},
		{"nurse jobs", "https://www.nursejobs.com/view", "Nurse", "Nurse (Night shift)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), c.link, r59cPage(c.title, r60aNurse))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(t.Context(), a.JobID, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			b, err := p.AddPage(t.Context(), c.link, r59cPage(c.edited, r60aNurse+"Ek olarak ameliyathanede de görev alacaktır, servis ve yemek sağlanır. "))
			if err != nil {
				t.Fatal(err)
			}
			if b.JobID != a.JobID {
				t.Errorf("%q became a second job beside the saved %q", c.edited, c.title)
			}
		})
	}
}

// GetJob gives the address of the copy that is online (liveAddress), and
// fillFromPage writes it back as the address of the kept job's own posting.
func TestR61APageOfTheKeptJobKeepsItsAddress(t *testing.T) {
	const own, other = "https://www.linkedin.com/jobs/view/4012345678/", "https://jobs.example.com/acme/1"
	for _, merged := range []bool{false, true} {
		t.Run(map[bool]string{false: "control: not merged", true: "own posting gone, a merged copy online"}[merged], func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			ctx := t.Context()
			mail := model.Job{CanonicalKey: "mail|hemsire", Source: "email:linkedin", SourceID: "4012345678", URL: own, ApplyURL: own, Title: "Servis Hemşiresi", Company: "Acme", CompanySlug: "mail-acme",
				Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown}
			mail.Postings = []model.Posting{{Source: mail.Source, SourceID: mail.SourceID, URL: own, ApplyURL: own}}
			board := model.Job{CanonicalKey: "acme|hemsire", Source: model.ATSLever, SourceID: "1", URL: other, ApplyURL: other + "/apply", Title: "Servis Hemşiresi", Company: "Acme", CompanySlug: "acme",
				Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, DescriptionText: "Hemşire arıyoruz."}
			board.Postings = []model.Posting{{Source: board.Source, SourceID: "1", URL: other, ApplyURL: other + "/apply"}}
			ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{mail, board})
			if err != nil {
				t.Fatal(err)
			}
			if merged {
				if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-17T10:00:00Z"); err != nil {
					t.Fatal(err)
				}
				if err := st.CloseJobByURL(ctx, "email:linkedin", own); err != nil {
					t.Fatal(err)
				}
				if j, _ := st.GetJob(ctx, ids[0]); j.Closed || j.URL != other { // control: R59B-5
					t.Fatalf("setup: closed %v, %s", j.Closed, j.URL)
				}
			}
			a, err := p.AddPage(ctx, own, r59cPage("Servis Hemşiresi", r60aNurse))
			if err != nil || a.JobID != ids[0] {
				t.Fatalf("setup: %+v %v", a, err)
			}
			var posting, stored string
			if err := st.DB().QueryRow(`SELECT s.url, j.url FROM job_sources s JOIN jobs j ON j.id = s.job_id WHERE j.id = ? AND s.source = 'email:linkedin'`, ids[0]).Scan(&posting, &stored); err != nil {
				t.Fatal(err)
			}
			if posting != own || stored != own {
				t.Errorf("the LinkedIn posting is stored with the address %s (job: %s), want %s", posting, stored, own)
			}
		})
	}
}
