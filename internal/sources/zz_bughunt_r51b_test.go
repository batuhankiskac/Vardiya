// file: internal/sources/zz_bughunt_r51b_test.go
package sources

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r51HN(t *testing.T, line string) RawJob {
	t.Helper()
	j, ok := ParseHNComment(hnItem{ID: 1, Text: line + "<p>We are hiring."})
	if !ok {
		t.Fatalf("%q was not read", line)
	}
	return j
}

// A role outside software written in one part with its place or its type of
// work is lost: the job is called "Open roles".
func TestR51HNRoleWithPlaceOrType(t *testing.T) {
	for _, c := range [][2]string{
		{"Acme | Registered Nurse | Boston, MA | Full-time", "Registered Nurse"}, // control
		{"Acme | Support Engineer (Remote) | Full-time", "Support Engineer"},     // control
		{"Acme | Multiple roles | Canada, US | Full-time", "Multiple roles"},     // control
		{"Acme | Full-time Registered Nurse | Boston, MA", "Registered Nurse"},
		{"Acme | Customer Support Specialist (Remote) | Full-time", "Customer Support Specialist"},
		{"Acme | Account Executive (London) | Hybrid", "Account Executive"},
		{"Acme | Remote (US) | Technical Writer, Contract", "Technical Writer"},
	} {
		if j := r51HN(t, c[0]); !strings.Contains(j.Title, c[1]) {
			t.Errorf("%q: title %q, location %q; want %q in the title", c[0], j.Title, j.LocationText, c[1])
		}
	}
}

// Pay, funding stage or web address becomes the title although a role follows,
// and a role outside software is dropped beside one inside.
func TestR51HNOtherPartIsNoTitle(t *testing.T) {
	for _, c := range [][2]string{
		{"Acme | NYC | Bookkeeper | $120k-$150k", "Bookkeeper"},               // control
		{"Acme | NYC | $120k-$150k | Software Engineer", "Software Engineer"}, // control
		{"Acme | https://acme.com | Recruiter | NYC", "Recruiter"},            // control
		{"Acme | NYC | $120k-$150k | Bookkeeper", "Bookkeeper"},
		{"Acme | Series B | Recruiter | NYC", "Recruiter"},
		{"Acme | acme.com | Recruiter | NYC", "Recruiter"},
		{"Acme | Software Engineer | Technical Writer | Remote", "Technical Writer"},
	} {
		if j := r51HN(t, c[0]); !strings.Contains(j.Title, c[1]) {
			t.Errorf("%q: title %q, want %q in it", c[0], j.Title, c[1])
		}
	}
}

type r51Doer string

func (b r51Doer) Do(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b))), Request: r}, nil
}

func r51Fetch(t *testing.T, def, body string) ([]RawJob, error) {
	t.Helper()
	d, err := ParseDef([]byte(def))
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&Declarative{Def: d}).Fetch(context.Background(), r51Doer(body), Request{Company: d.Company()})
	return res.Jobs, err
}

const r51JSON = `
id: r51
name: R51
kind: json
request: {url: "https://jobs.example.com/api"}
items: jobs
fields: {title: title, url: url, location: place, remote: remote, employment: type}
`

const r51RSS = `
id: r51
name: R51
kind: rss
request: {url: "https://jobs.example.com/feed"}
fields: {title: title, url: link, description: description}
`

func TestR51DeclRemoteDenied(t *testing.T) {
	for _, c := range []struct {
		value string
		want  model.Remote
	}{
		{"Remote", model.RemoteRemote},      // control
		{"not remote", model.RemoteUnknown}, // control
		{"Uzaktan", model.RemoteRemote},     // control
		{"On-site", model.RemoteOnsite},     // control
		{"No remote", model.RemoteUnknown},
		{"Remote not possible", model.RemoteUnknown},
		{"Uzaktan değil", model.RemoteUnknown},
		{"Uzaktan çalışma yok", model.RemoteUnknown},
	} {
		jobs, err := r51Fetch(t, r51JSON, `{"jobs":[{"title":"Nurse","url":"/1","place":"Ankara","remote":"`+c.value+`"}]}`)
		if err != nil || len(jobs) != 1 {
			t.Fatal(jobs, err)
		}
		if jobs[0].RemoteHint != c.want && !(c.want == model.RemoteUnknown && jobs[0].RemoteHint == model.RemoteOnsite) {
			t.Errorf("%q: remote %q, location %q; want %q", c.value, jobs[0].RemoteHint, jobs[0].LocationText, c.want)
		}
	}
}

// Rest of CO-54, which mended the title only.
func TestR51EitherTypeIsNotPartTime(t *testing.T) {
	for _, c := range []struct {
		label string
		want  model.EmploymentType
	}{
		{"Full-time", model.EmploymentFullTime},    // control
		{"Part-time", model.EmploymentPartTime},    // control
		{"Yarı Zamanlı", model.EmploymentPartTime}, // control
		{"Full-time or part-time", ""},
		{"Full Time / Part Time", ""},
		{"Tam zamanlı / Yarı zamanlı", ""},
	} {
		got := employmentFromLabel(c.label)
		if c.want == "" && got == model.EmploymentPartTime || c.want != "" && got != c.want {
			t.Errorf("%q: %q, want %q (empty: anything but part-time)", c.label, got, c.want)
		}
	}
}

// One stray character must not cost the whole source.
func TestR51DeclStrayCharacter(t *testing.T) {
	feed := func(s string) string {
		return `<rss><channel><item><title>Nurse</title><link>https://a.example/1</link><description>Wards` + s +
			`and clinics</description></item><item><title>Cook</title><link>https://a.example/2</link></item></channel></rss>`
	}
	list := `{"jobs":[{"title":"Nurse","url":"/1"},{"title":"Cook","url":"/2"}]}`
	for _, c := range []struct{ name, def, body string }{
		{"control: rss", r51RSS, feed(" ")},
		{"control: rss with a byte order mark", r51RSS, "\ufeff" + feed(" ")},
		{"control: json", r51JSON, list},
		{"rss with a vertical tab from Word", r51RSS, feed("\v")},
		{"rss with &#11;", r51RSS, feed("&#11;")},
		{"json with a byte order mark", r51JSON, "\ufeff" + list},
	} {
		if jobs, err := r51Fetch(t, c.def, c.body); err != nil || len(jobs) != 2 {
			t.Errorf("%s: %d jobs, %v", c.name, len(jobs), err)
		}
	}
}
