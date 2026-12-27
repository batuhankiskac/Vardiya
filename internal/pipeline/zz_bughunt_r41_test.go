package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func h41ld(title, link string) string {
	return `<script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","url":"` + link + `","hiringOrganization":{"name":"Acme"},"description":"<p>` + strings.Repeat(title+" metni. ", 12) + `</p>"}</script>`
}
func h41body(title string) string {
	return `<main><h1>` + title + `</h1><p>` + strings.Repeat(title+" metni. ", 12) + `</p></main>`
}

func TestH41HashRoutes(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	a, err := p.AddPage(t.Context(), "https://jobs.example.com/#/ilan/1", h41body("Hemşire"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.AddPage(t.Context(), "https://jobs.example.com/#/ilan/2", h41body("Eczacı"))
	if err != nil {
		t.Fatal(err)
	}
	j, _ := p.Store.GetJob(t.Context(), b.JobID)
	if a.JobID == b.JobID || !b.Created {
		t.Errorf("second posting overwrote the first: %+v %+v", a, b)
	}
	if !strings.Contains(j.URL, "ilan/2") {
		t.Errorf("stored link %q does not open the posting", j.URL)
	}
}

func TestH41OpenPosting(t *testing.T) {
	for name, page := range map[string]string{
		"stale block of the job before": h41ld("Hemşire", "https://jobs.example.com/ilan/1") + h41ld("Eczacı", "https://jobs.example.com/ilan/2") + h41body("Eczacı"),
		"only the stale block is there": h41ld("Hemşire", "https://jobs.example.com/ilan/1") + h41body("Eczacı"),
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := setup(t, &fakeLLM{})
			r, err := p.AddPage(t.Context(), "https://jobs.example.com/ilan/2", page)
			if err != nil || r.Title != "Eczacı" {
				t.Errorf("%+v %v", r, err)
			}
		})
	}
}

// what pageHTML of extension/popup.js leaves of an ASP.NET page
func TestH41AspNet(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	full := `<title>Hemşire</title><body><form id="aspnetForm"><input type="hidden" name="__VIEWSTATE" value="x"><div><h1>Hemşire</h1><p>` + strings.Repeat("Hemşire arıyoruz. ", 12) + `</p></div></form></body>`
	if _, err := p.AddPage(t.Context(), "https://a.example.com/1", full); err != nil {
		t.Fatalf("control: %v", err)
	}
	sent := strings.Replace(full, ` value="x">`, ` value="">`, 1)
	if _, err := p.AddPage(t.Context(), "https://a.example.com/2", sent); err != nil {
		t.Error(err)
	}
}

func TestH41KnownFromBoard(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	const link = "https://boards.greenhouse.io/acme/jobs/7"
	job := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse}, sources.RawJob{SourceID: "7", URL: link, ApplyURL: link, Title: "Hemşire", DescriptionHTML: "<p>" + strings.Repeat("Hemşire metni. ", 12) + "</p>"})
	ids, _, err := p.Store.UpsertJobs(t.Context(), model.FormatTime(p.Now()), []model.Job{job})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.AddPage(t.Context(), link, h41ld("Hemşire", link))
	if err != nil || r.Created || r.JobID != ids[0] {
		t.Errorf("board job %d, page: %+v %v", ids[0], r, err)
	}
}

func TestH41Hidden(t *testing.T) {
	p, _ := setup(t, &fakeLLM{})
	r, err := p.AddPage(t.Context(), "https://jobs.example.com/ilan/2", strings.Replace(h41body("Hemşire"), "<main>", "<main hidden>", 1)+h41body("Eczacı"))
	if err != nil || r.Title != "Eczacı" {
		t.Errorf("%+v %v", r, err)
	}
}

var _ = context.Background
