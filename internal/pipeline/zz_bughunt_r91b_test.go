package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A board shows one posting under several addresses with the same number in them. The
// extension itself sends the user to the address of the frame ("job_app").
func TestBughuntR91BPostingUnderAnotherAddress(t *testing.T) {
	text := strings.Repeat("Experience in intensive care and night shifts is welcome in our house. ", 5)
	for _, c := range []struct {
		name         string
		ats          model.ATS
		id           string
		stored, page string
		same         bool
	}{
		{"frame of the employer's page", model.ATSGreenhouse, "4567890", "https://acme.example/careers?gh_jid=4567890", "https://boards.greenhouse.io/embed/job_app?for=acme&token=4567890", true},
		{"old and new board address", model.ATSGreenhouse, "4567890", "https://job-boards.greenhouse.io/acme/jobs/4567890", "https://boards.greenhouse.io/acme/jobs/4567890", true},
		{"application form", model.ATSAshby, "0b1c2d3e-1111-4222-8333-444455556666", "https://jobs.ashbyhq.com/acme/0b1c2d3e-1111-4222-8333-444455556666", "https://jobs.ashbyhq.com/acme/0b1c2d3e-1111-4222-8333-444455556666/application", true},
		// Controls: right today.
		{"control: same address", model.ATSGreenhouse, "4567890", "https://boards.greenhouse.io/acme/jobs/4567890", "https://boards.greenhouse.io/acme/jobs/4567890?gh_src=abc", true},
		{"control: another number", model.ATSGreenhouse, "4567890", "https://job-boards.greenhouse.io/acme/jobs/4567890", "https://boards.greenhouse.io/acme/jobs/4567891", false},
		{"control: another employer", model.ATSGreenhouse, "4567890", "https://job-boards.greenhouse.io/acme/jobs/4567890", "https://careers.other.example/jobs/4567890", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			j := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: c.ats},
				sources.RawJob{SourceID: c.id, URL: c.stored, ApplyURL: c.stored, Title: "Nurse", LocationText: "Berlin", DescriptionHTML: "<p>" + text + "</p>"})
			ids, _, err := st.UpsertJobs(t.Context(), "2026-12-16T10:00:00Z", []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(t.Context(), ids[0], model.StateApplied); err != nil {
				t.Fatal(err)
			}
			r, err := p.AddPage(t.Context(), c.page, `<html><head><title>Nurse</title></head><body><h1>Nurse</h1><p>`+text+`</p></body></html>`)
			if err != nil {
				t.Fatal(err)
			}
			if (r.JobID == ids[0]) != c.same {
				t.Errorf("%s: job %d (created %v), the job applied to is %d", c.page, r.JobID, r.Created, ids[0])
			}
		})
	}
}
