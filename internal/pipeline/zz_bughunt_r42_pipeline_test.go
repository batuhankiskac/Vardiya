package pipeline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func r42ld(title, link string) string {
	return `<script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","url":"` + link + `","hiringOrganization":{"name":"Acme"},"description":"<p>` + strings.Repeat("Gece vardiyasında hasta bakımı. ", 12) + `</p>"}</script>`
}

func r42board(id, link, title string) model.Job {
	return collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse}, sources.RawJob{SourceID: id, URL: link, ApplyURL: link, Title: title, DescriptionHTML: "<p>" + strings.Repeat("Hemşire metni. ", 12) + "</p>"})
}

func TestR42EmailJobGetsPageText(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	const link = "https://www.linkedin.com/jobs/view/4012345678/"
	e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: link, Title: "Hemşire", Company: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := p.Store.GetJob(t.Context(), e.JobID)
	r, err := p.AddPage(t.Context(), b.URL, r42ld("Hemşire", b.URL))
	if err != nil {
		t.Fatal(err)
	}
	j, _ := p.Store.GetJob(t.Context(), r.JobID)
	if !strings.Contains(j.DescriptionText, "hasta bakımı") {
		t.Errorf("text of the page sent by the user is lost: %+v, text %q", r, j.DescriptionText)
	}
}

func TestR42ManyPostingsOneAddress(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	var jobs []model.Job
	for i := range 600 {
		jobs = append(jobs, r42board(fmt.Sprint(i), fmt.Sprintf("https://acme.com/careers?gh_jid=%d", 1000+i), fmt.Sprintf("Hemşire %d", i)))
	}
	ids, _, err := p.Store.UpsertJobs(t.Context(), model.FormatTime(p.Now()), jobs)
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://acme.com/careers?gh_jid=1590"
	r, err := p.AddPage(t.Context(), link, r42ld("Hemşire 590", link))
	if err != nil || r.Created || r.JobID != ids[590] {
		t.Errorf("board job %d, page: %+v %v", ids[590], r, err)
	}
}

func TestR42OwnBlockRefused(t *testing.T) {
	for name, c := range map[string][2]string{
		"apply link": {"https://jobs.example.com/ilan/2/apply", "Hemşire (Gece)"},
		"suffix":     {"https://jobs.example.com/tr/ilan/2", "Hemşire (m/f/d)"},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := setup(t, &fakeLLM{})
			r, err := p.AddPage(t.Context(), "https://jobs.example.com/ilan/2", r42ld(c[1], c[0])+`<main><h1>Hemşire</h1><p>`+strings.Repeat("Hemşire metni. ", 12)+`</p></main>`)
			if err != nil || !r.FromLD || r.Company != "Acme" {
				t.Errorf("%+v %v", r, err)
			}
		})
	}
}

func TestR42ClosedBoardJob(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	const link = "https://boards.greenhouse.io/acme/jobs/7"
	if _, _, err := st.UpsertJobs(t.Context(), model.FormatTime(p.Now()), []model.Job{r42board("7", link, "Hemşire")}); err != nil {
		t.Fatal(err)
	}
	if err := st.CloseJobByURL(t.Context(), string(model.ATSGreenhouse), link); err != nil {
		t.Fatal(err)
	}
	r, err := p.AddPage(t.Context(), link, r42ld("Hemşire", link))
	if err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(t.Context(), r.JobID)
	if j.Closed {
		t.Errorf("job added by hand is closed: %+v", r)
	}
}

func TestR42ManualFirst(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	const link = "https://boards.greenhouse.io/acme/jobs/7"
	a, err := p.AddPage(t.Context(), link, r42ld("Hemşire", link))
	if err != nil {
		t.Fatal(err)
	}
	ids, _, err := st.UpsertJobs(t.Context(), model.FormatTime(p.Now()), []model.Job{r42board("7", link, "Hemşire")})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.AddPage(t.Context(), link, r42ld("Hemşire", link))
	if err != nil || r.JobID != a.JobID {
		t.Errorf("first %d, board %d, again: %+v %v", a.JobID, ids[0], r, err)
	}
}

func TestR42VisitFragment(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	const link = "https://jobs.example.com/ilan/2"
	a, err := p.AddPage(t.Context(), link, r42ld("Hemşire", link))
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.AddPage(t.Context(), link+"#utm_source=mail", r42ld("Hemşire", link))
	if err != nil || b.JobID != a.JobID {
		t.Errorf("same page twice: %+v %+v %v", a, b, err)
	}
}
