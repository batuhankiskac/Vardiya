package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func r43page(h1 string) string {
	return `<html><head><title>` + h1 + ` | LinkedIn</title></head><body><main><h1>` + h1 + `</h1><p>` + strings.Repeat("Gece vardiyasında hasta bakımı. ", 20) + `</p></main></body></html>`
}

func TestR43HashRoutes(t *testing.T) {
	for _, h := range []string{"#job=", "#jobs/"} {
		p, st := setup(t, &fakeLLM{})
		const base = "https://careers.example.com/"
		a, err := p.AddPage(t.Context(), base+h+"1", r43page("Hemşire"))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserState(t.Context(), a.JobID, model.StateApplied); err != nil {
			t.Fatal(err)
		}
		b, err := p.AddPage(t.Context(), base+h+"2", r43page("Aşçı"))
		if err != nil {
			t.Fatal(err)
		}
		if j, _ := st.GetJob(t.Context(), a.JobID); a.JobID == b.JobID || j.Title != "Hemşire" {
			t.Errorf("%s: applied job %d became %q (second %d)", h, a.JobID, j.Title, b.JobID)
		}
	}
}

func TestR43MailCompanyKept(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: "https://www.linkedin.com/jobs/view/4012345678/", Title: "Hemşire", Company: "Acme Hastanesi", Location: "Kadıköy, İstanbul"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.GetJob(t.Context(), e.JobID)
	r, err := p.AddPage(t.Context(), b.URL, r43page("Hemşire"))
	if err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(t.Context(), r.JobID)
	if r.JobID != e.JobID || j.Company != b.Company || j.LocationText != b.LocationText || r.Company != b.Company {
		t.Errorf("company %q -> %q (told %q), place %q -> %q", b.Company, j.Company, r.Company, b.LocationText, j.LocationText)
	}
	if !strings.Contains(j.DescriptionText, "hasta bakımı") {
		t.Errorf("text %q", j.DescriptionText)
	}
}

func TestR43OtherBlock(t *testing.T) {
	const page = "https://jobs.example.com/ilan/1"
	h1 := `<main><h1>Nurse</h1><p>` + strings.Repeat("Nurse text of the page. ", 12) + `</p></main>`
	for name, blocks := range map[string]string{
		"two blocks":  r42ld("Senior Nurse", "") + r42ld("Nurse", ""),
		"stale block": r42ld("Senior Nurse Manager", "https://jobs.example.com/ilan/2"),
	} {
		p, _ := setup(t, &fakeLLM{})
		r, err := p.AddPage(t.Context(), page, blocks+h1)
		if err != nil || r.Title != "Nurse" {
			t.Errorf("%s: %+v %v", name, r, err)
		}
	}
}

func TestR43MergedMailJob(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	const li = "https://www.linkedin.com/jobs/view/4012345678/"
	a, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: "https://tr.indeed.com/viewjob?jk=0123456789abcdef", Title: "Hemşire", Company: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: li, Title: "Hemşire", Company: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO job_merges(job_id, into_id, merged_at) VALUES (?,?,?)`, b.JobID, a.JobID, model.FormatTime(p.Now())); err != nil {
		t.Fatal(err)
	}
	r, err := p.AddPage(t.Context(), li, r42ld("Hemşire", li))
	if err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(t.Context(), r.JobID); r.JobID != a.JobID || !strings.Contains(j.DescriptionText, "hasta bakımı") {
		t.Errorf("opened %d (kept %d, copy %d): text %q", r.JobID, a.JobID, b.JobID, j.DescriptionText)
	}
}

func TestR43MailJobRealAddress(t *testing.T) {
	for _, c := range [][2]string{
		{"https://www.linkedin.com/jobs/view/4012345678/", "https://tr.linkedin.com/jobs/view/hemsire-at-acme-4012345678?position=1&pageNum=0"},
		{"https://www.linkedin.com/jobs/view/4012345678/", "https://www.linkedin.com/jobs/collections/recommended/?currentJobId=4012345678"},
		{"https://www.linkedin.com/jobs/view/4012345678/", "https://www.linkedin.com/jobs/view/4012345678/?eBP=abc&refId=x&trackingId=y"},
		{"https://tr.indeed.com/viewjob?jk=0123456789abcdef", "https://tr.indeed.com/viewjob?jk=0123456789abcdef&from=serp&vjs=3"},
	} {
		p, _ := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: c[0], Title: "Hemşire", Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		r, err := p.AddPage(t.Context(), c[1], r42ld("Hemşire", ""))
		if err != nil {
			t.Fatal(err)
		}
		if r.JobID != e.JobID {
			t.Errorf("%s: a second job", c[1])
		}
	}
}
