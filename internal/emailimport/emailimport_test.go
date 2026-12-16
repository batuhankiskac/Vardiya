package emailimport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, name string) []Candidate {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := ParseInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	return Extract(msgs)
}

func byURL(cs []Candidate, url string) (Candidate, bool) {
	for _, c := range cs {
		if c.URL == url {
			return c, true
		}
	}
	return Candidate{}, false
}

func TestLinkedInHTMLAndPlain(t *testing.T) {
	raw, _ := os.ReadFile("testdata/linkedin.eml")
	msgs, err := ParseInput(raw)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("parse: %v %d", err, len(msgs))
	}
	m := msgs[0]
	if m.From != "jobalerts-noreply@linkedin.com" || m.FromDomain() != "linkedin.com" {
		t.Errorf("from = %q", m.From)
	}
	if !strings.Contains(m.Subject, "yazılım stajyeri") {
		t.Errorf("subject not decoded: %q", m.Subject)
	}
	if m.DateString() != "2026-12-14T08:15:00Z" {
		t.Errorf("date = %q", m.DateString())
	}
	cs := Extract(msgs)
	if len(cs) != 3 {
		t.Fatalf("got %d candidates: %+v", len(cs), cs)
	}
	c, ok := byURL(cs, "https://www.linkedin.com/jobs/view/3912345678")
	if !ok {
		t.Fatalf("canonical LinkedIn URL missing: %+v", cs)
	}
	if c.Title != "Yazılım Stajyeri" || c.Company != "Acme Teknoloji" || c.Location != "Istanbul, Türkiye" {
		t.Errorf("job 1 = %+v", c)
	}
	if c.Source != "email:linkedin" || c.FetchPage {
		t.Errorf("source/fetch = %q %v", c.Source, c.FetchPage)
	}
	// "Company · Location" in one run and a slug style /jobs/view/<slug>-<id> URL.
	c2, ok := byURL(cs, "https://www.linkedin.com/jobs/view/3912345999")
	if !ok || c2.Company != "Globex Yazılım" || c2.Location != "Ankara, Türkiye" {
		t.Errorf("job 2 = %+v ok=%v", c2, ok)
	}
	// currentJobId on a search page.
	if c3, ok := byURL(cs, "https://www.linkedin.com/jobs/view/3912000111"); !ok || c3.Company != "Initech" {
		t.Errorf("job 3 = %+v ok=%v", c3, ok)
	}
	for _, c := range cs {
		if c.Title == "Unsubscribe" || strings.Contains(c.URL, "unsubscribe") {
			t.Errorf("footer link leaked: %+v", c)
		}
	}
}

func TestLinkedInPlainTextOnly(t *testing.T) {
	raw := []byte("From: x <jobalerts-noreply@linkedin.com>\nSubject: s\nContent-Type: text/plain\n\nYour alerts\n\nData Scientist Intern\nInitech\nIzmir\nView job: https://www.linkedin.com/comm/jobs/view/3999999999/?trackingId=1\n")
	msgs, _ := ParseInput(raw)
	cs := Extract(msgs)
	if len(cs) != 1 || cs[0].Title != "Data Scientist Intern" || cs[0].Company != "Initech" || cs[0].Location != "Izmir" {
		t.Fatalf("%+v", cs)
	}
}

func TestIndeedBase64(t *testing.T) {
	cs := load(t, "indeed.eml")
	if len(cs) != 2 {
		t.Fatalf("%d: %+v", len(cs), cs)
	}
	c, ok := byURL(cs, "https://tr.indeed.com/viewjob?jk=1a2b3c4d5e6f7a8b")
	if !ok || c.Title != "Veri Mühendisi Stajyeri" || c.Company != "Umbrella Corp" || c.Location != "Istanbul" || c.Source != "email:indeed" {
		t.Errorf("job 1 = %+v ok=%v", c, ok)
	}
	c2, ok := byURL(cs, "https://www.indeed.com/viewjob?jk=ffeeddccbbaa9988")
	if !ok || c2.Company != "Hooli" || c2.Location != "Remote" {
		t.Errorf("job 2 = %+v ok=%v", c2, ok)
	}
	if c.FetchPage {
		t.Error("Indeed pages must never be fetched")
	}
}

func TestGlassdoor(t *testing.T) {
	cs := load(t, "glassdoor.eml")
	if len(cs) != 2 {
		t.Fatalf("%d: %+v", len(cs), cs)
	}
	c, ok := byURL(cs, "https://www.glassdoor.com/job-listing/j?jl=1009876543")
	if !ok || c.Title != "Software Engineering Intern" || c.Company != "Wayne Enterprises" || c.Location != "Istanbul" || c.FetchPage {
		t.Errorf("job 1 = %+v ok=%v", c, ok)
	}
	if _, ok := byURL(cs, "https://www.glassdoor.com/job-listing/j?jl=1009111222"); !ok {
		t.Error("job-listing URL with jl param not found")
	}
}

func TestKariyerNetUnwrapsTracking(t *testing.T) {
	cs := load(t, "kariyernet.eml")
	if len(cs) != 2 {
		t.Fatalf("%d: %+v", len(cs), cs)
	}
	c, ok := byURL(cs, "https://www.kariyer.net/is-ilani/yazilim-stajyeri-umbrella-teknoloji-7654321")
	if !ok || c.Title != "Yazılım Stajyeri" || c.Company != "Umbrella Teknoloji A.Ş." || c.Location != "İstanbul(Avr.)" {
		t.Errorf("job 1 = %+v ok=%v", c, ok)
	}
	if !c.FetchPage || c.Source != "email:kariyernet" {
		t.Errorf("fetch/source = %v %q", c.FetchPage, c.Source)
	}
}

func TestYouthall(t *testing.T) {
	cs := load(t, "youthall.eml")
	if len(cs) != 2 {
		t.Fatalf("%d: %+v", len(cs), cs)
	}
	c, ok := byURL(cs, "https://www.youthall.com/tr/internships/yazilim-stajyeri-yildiz-holding/")
	if !ok || c.Title != "Yazılım Stajyeri" || c.Company != "Yıldız Holding" || c.Location != "İstanbul" || !c.FetchPage {
		t.Errorf("job 1 = %+v ok=%v", c, ok)
	}
}

func TestMboxSplitDedupAndUnescape(t *testing.T) {
	raw, _ := os.ReadFile("testdata/alerts.mbox")
	msgs, err := ParseInput(raw)
	if err != nil || len(msgs) != 3 {
		t.Fatalf("msgs=%d err=%v", len(msgs), err)
	}
	cs := Extract(msgs)
	if len(cs) != 2 {
		t.Fatalf("want 2 deduplicated candidates, got %d: %+v", len(cs), cs)
	}
	if cs[0].URL != "https://www.linkedin.com/jobs/view/3912345678" || cs[0].Count != 2 {
		t.Errorf("first = %+v", cs[0])
	}
	if cs[1].Title != "Data Intern" || cs[1].Company != "Globex" || cs[1].Location != "Ankara" {
		t.Errorf("second = %+v", cs[1])
	}
}

func TestPastedHTMLWithoutHeaders(t *testing.T) {
	msgs, err := ParseInput([]byte(`<p><a href="https://www.youthall.com/tr/jobs/x-y/">X Role</a></p><p>Corp</p>`))
	if err != nil {
		t.Fatal(err)
	}
	cs := Extract(msgs)
	if len(cs) != 1 || cs[0].Title != "X Role" || cs[0].Company != "Corp" {
		t.Fatalf("%+v", cs)
	}
}

func TestClassify(t *testing.T) {
	good := map[string]string{
		"https://www.linkedin.com/comm/jobs/view/3912345678/?trackingId=a":                                "https://www.linkedin.com/jobs/view/3912345678",
		"https://tr.linkedin.com/jobs/view/senior-dev-at-x-1234567890":                                    "https://www.linkedin.com/jobs/view/1234567890",
		"https://track.example.net/r?u=https%3A%2F%2Fwww.linkedin.com%2Fjobs%2Fview%2F1234567890%3Fa%3D1": "https://www.linkedin.com/jobs/view/1234567890",
		"https://www.kariyer.net/is-ilani/abc-def-1234567?x=1":                                            "https://www.kariyer.net/is-ilani/abc-def-1234567",
		"https://indeed.com/viewjob?jk=0123456789abcdef&tk=1":                                             "https://www.indeed.com/viewjob?jk=0123456789abcdef",
	}
	for in, want := range good {
		l, ok := Classify(in)
		if !ok || l.URL != want {
			t.Errorf("Classify(%q) = %+v ok=%v, want %q", in, l, ok, want)
		}
	}
	for _, in := range []string{
		"https://evil-linkedin.com/jobs/view/1234567890",
		"https://linkedin.com.evil.example/jobs/view/1234567890",
		"https://www.linkedin.com/in/someone",
		"https://www.kariyer.net/firma-profil/acme",
		"javascript:alert(1)",
		"https://example.com/?url=notaurl",
		"ftp://www.kariyer.net/is-ilani/a-1234567",
	} {
		if l, ok := Classify(in); ok {
			t.Errorf("Classify(%q) accepted: %+v", in, l)
		}
	}
}

func TestHostileInputDoesNotPanic(t *testing.T) {
	for _, in := range []string{
		"From x\n\nFrom y\n",
		"Content-Type: multipart/mixed; boundary=\"b\"\n\n--b\nContent-Type: multipart/mixed; boundary=\"b\"\n\n--b\n",
		"Subject: =?bogus?Q?abc?=\n\nbody",
		"\x00\x01\x02",
	} {
		msgs, err := ParseInput([]byte(in))
		if err == nil {
			Extract(msgs)
		}
	}
}

func TestDescriptionFallback(t *testing.T) {
	c := Candidate{Title: "T", Company: "C", Snippet: "T\nC", Subject: "Alert"}
	d := c.Description()
	if !strings.Contains(d, "T\nC") || !strings.Contains(d, "Alert") {
		t.Errorf("description = %q", d)
	}
}
