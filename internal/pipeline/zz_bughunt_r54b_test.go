// file: internal/pipeline/zz_bughunt_r54b_test.go
package pipeline

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

type r54bPage string

func (p r54bPage) Do(r *http.Request) (*http.Response, error) {
	code, body := 200, string(p)
	if r.URL.Path == "/robots.txt" {
		code, body = 404, ""
	}
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

const (
	r54bKariyer = "https://www.kariyer.net/is-ilani/acme-hastanesi-hemsire-1234567"
	r54bText    = "Gece vardiyasında hasta bakımı yapacak hemşire arıyoruz. "
)

func r54bCandidate() emailimport.Candidate {
	return emailimport.Candidate{URL: r54bKariyer, Title: "Hemşire", Company: "Acme Hastanesi", Location: "Kadıköy, İstanbul", Snippet: "Hemşire\nAcme Hastanesi\nKadıköy, İstanbul"}
}

// The page of a mail job names only its site: employer and place of the mail stay.
func TestR54BMailJobKeepsEmployer(t *testing.T) {
	for name, page := range map[string]string{
		"page without a site name":    `<head><title>Hemşire</title></head><main><h1>Hemşire</h1><p>` + strings.Repeat(r54bText, 5) + `</p></main>`,
		"control: page with its data": `<script type="application/ld+json">{"@type":"JobPosting","title":"Hemşire","description":"` + strings.Repeat(r54bText, 5) + `","hiringOrganization":{"name":"Acme Hastanesi"},"jobLocation":{"address":{"addressLocality":"Kadıköy, İstanbul"}}}</script><h1>Hemşire</h1>`,
		"page with a site name":       `<head><title>Hemşire</title><meta property="og:site_name" content="Kariyer.net"></head><main><h1>Hemşire</h1><p>` + strings.Repeat(r54bText, 5) + `</p></main>`,
	} {
		t.Run(name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			r, err := p.AddEmailJob(t.Context(), webfetch.New(r54bPage(page)), r54bCandidate())
			if err != nil || !r.Fetched {
				t.Fatalf("control: %+v %v", r, err)
			}
			j, err := st.GetJob(t.Context(), r.JobID)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(j.DescriptionText, "hasta bakımı") {
				t.Fatalf("control: text %q", j.DescriptionText)
			}
			if j.Company != "Acme Hastanesi" {
				t.Errorf("employer %q, the mail said %q", j.Company, "Acme Hastanesi")
			}
			if !strings.Contains(j.LocationText, "Kadıköy") {
				t.Errorf("place %q, the mail said %q", j.LocationText, "Kadıköy, İstanbul")
			}
		})
	}
}

// Control: a captured page of a real posting on Youthall, which has its data as JSON-LD.
func TestR54BControlRealYouthallPage(t *testing.T) {
	page, err := os.ReadFile("../youthall/testdata/job_shell.html")
	if err != nil {
		t.Fatal(err)
	}
	p, st := setup(t, &fakeLLM{})
	r, err := p.AddEmailJob(t.Context(), webfetch.New(r54bPage(page)), emailimport.Candidate{
		URL: "https://www.youthall.com/tr/Shell/it-internship_1330/", Title: "IT Internship", Company: "Shell", Location: "İstanbul"})
	if err != nil || !r.Fetched {
		t.Fatalf("control: %+v %v", r, err)
	}
	j, _ := st.GetJob(t.Context(), r.JobID)
	if j.Company != "Shell" || j.City != "İstanbul" {
		t.Errorf("%q at %q in %q (%q), the mail said Shell, İstanbul", j.Title, j.Company, j.City, j.LocationText)
	}
}

// A robot check or login page answered with status 200 is not the posting.
func TestR54BMailJobRobotCheck(t *testing.T) {
	p, st := setup(t, &fakeLLM{})
	wall := `<head><title>Güvenlik Doğrulaması</title></head><main><h1>Güvenlik Doğrulaması</h1><p>` + strings.Repeat("Devam etmek için robot olmadığını doğrula. ", 5) + `</p></main>`
	r, err := p.AddEmailJob(t.Context(), webfetch.New(r54bPage(wall)), r54bCandidate())
	if err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(t.Context(), r.JobID)
	if j.Title != "Hemşire" || j.Company != "Acme Hastanesi" || r.Warning == "" {
		t.Errorf("job is now %q at %q, warning %q", j.Title, j.Company, r.Warning)
	}
	// Control: the same page sent by hand for a mail job does not rename it.
	p, st = setup(t, &fakeLLM{})
	c := r54bCandidate()
	c.URL = "https://www.linkedin.com/jobs/view/4012345678"
	r, err = p.AddEmailJob(t.Context(), nil, c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.AddPage(t.Context(), c.URL, wall); err != nil {
		t.Fatal(err)
	}
	if j, _ = st.GetJob(t.Context(), r.JobID); j.Title != "Hemşire" {
		t.Fatalf("control: %q", j.Title)
	}
}

func r54bLinkedIn(title string) string {
	return `<head><title>` + title + ` | Acme | LinkedIn</title></head><main><h1>` + title + `</h1><p>` + strings.Repeat(r54bText, 5) + `</p></main>`
}

// The same posting sent twice from the browser is one job.
func TestR54BSamePostingSentTwice(t *testing.T) {
	const first = "https://www.linkedin.com/jobs/view/4012345678/"
	for _, c := range []struct {
		name, first, second string
		same                bool
	}{
		{"control: same address", first, first, true},
		{"control: utm", first, first + "?utm_source=x", true},
		{"control: another posting", first, "https://www.linkedin.com/jobs/view/4099999999/", false},
		{"visit parameters", first, first + "?eBP=CwEAAAGT&refId=a1&trackingId=b2", true},
		{"from the list", first, "https://www.linkedin.com/jobs/collections/recommended/?currentJobId=4012345678", true},
		{"public page", first, "https://tr.linkedin.com/jobs/view/hemsire-at-acme-4012345678?position=1&pageNum=0", true},
		{"indeed", "https://tr.indeed.com/viewjob?jk=0123456789abcdef&from=serp&tk=1a", "https://tr.indeed.com/viewjob?jk=0123456789abcdef&from=shareddesktop&tk=9z", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), c.first, r54bLinkedIn("Hemşire"))
			if err != nil || !a.Created {
				t.Fatalf("control: %+v %v", a, err)
			}
			if err := st.SetUserState(t.Context(), a.JobID, model.StateApplied); err != nil {
				t.Fatal(err)
			}
			b, err := p.AddPage(t.Context(), c.second, r54bLinkedIn("Hemşire"))
			if err != nil {
				t.Fatal(err)
			}
			if (a.JobID == b.JobID) != c.same {
				j, _ := st.GetJob(t.Context(), b.JobID)
				t.Errorf("jobs %d and %d, created again: %v, state of the second %q", a.JobID, b.JobID, b.Created, j.UserState)
			}
		})
	}
}

// Indeed shows a posting beside its list under "vjk".
func TestR54BIndeedListAddress(t *testing.T) {
	for _, page := range []string{"https://tr.indeed.com/viewjob?jk=0123456789abcdef", "https://tr.indeed.com/jobs?q=hem%C5%9Fire&l=istanbul&vjk=0123456789abcdef"} {
		p, _ := setup(t, &fakeLLM{})
		e, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: "https://tr.indeed.com/rc/clk?jk=0123456789abcdef", Title: "Hemşire", Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		r, err := p.AddPage(t.Context(), page, r54bLinkedIn("Hemşire"))
		if err != nil {
			t.Fatal(err)
		}
		if r.JobID != e.JobID {
			t.Errorf("%s: a second job", page)
		}
	}
}

func TestR54BMailJobTextInEnglish(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	p, st := setup(t, &fakeLLM{})
	r, err := p.AddEmailJob(t.Context(), nil, emailimport.Candidate{URL: "https://www.linkedin.com/jobs/view/4012345678", Title: "Nurse", Company: "Acme", Location: "Leeds"})
	if err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(t.Context(), r.JobID)
	if !strings.Contains(j.DescriptionText, "Leeds") {
		t.Fatalf("control: %q", j.DescriptionText)
	}
	if strings.Contains(j.DescriptionText, "Bu ilan") {
		t.Errorf("English UI: %q", j.DescriptionText)
	}
}
