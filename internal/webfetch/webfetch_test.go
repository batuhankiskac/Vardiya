package webfetch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const robotsSample = `User-agent: *
Allow: /
Disallow: /crm/
Disallow: /*?hl
Disallow: /private$
Allow: /crm/public

User-agent: ClaudeBot
Disallow: /

User-agent: vardiya
Disallow: /only-us/
`

func TestRobots(t *testing.T) {
	star := parseRobots(robotsSample, "somebot")
	for path, want := range map[string]bool{
		"/tr/jobs/x": true, "/crm/a": false, "/crm/public": true, "/x?hl=en": false,
		"/private": false, "/private/ok": true, "/": true,
	} {
		if got := star.allowed(path); got != want {
			t.Errorf("* group: allowed(%q) = %v, want %v", path, got, want)
		}
	}
	ours := parseRobots(robotsSample, "vardiya")
	if ours.allowed("/only-us/x") || !ours.allowed("/crm/a") {
		t.Error("specific agent group must replace the * group")
	}
	if !parseRobots("", "x").allowed("/anything") {
		t.Error("empty robots allows everything")
	}
}

func TestFetcherRobotsAndGone(t *testing.T) {
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits[r.URL.Path]++
		switch r.URL.Path {
		case "/robots.txt":
			io.WriteString(w, "User-agent: *\nDisallow: /secret/\n")
		case "/gone":
			w.WriteHeader(410)
		case "/ok":
			io.WriteString(w, "<html><body>hi</body></html>")
		default:
			io.WriteString(w, "x")
		}
	}))
	defer srv.Close()
	f := New(srv.Client())
	ctx := context.Background()
	if _, err := f.FetchPage(ctx, srv.URL+"/ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.FetchPage(ctx, srv.URL+"/secret/x"); err != ErrDisallowed {
		t.Errorf("err = %v, want ErrDisallowed", err)
	}
	if _, err := f.FetchPage(ctx, srv.URL+"/gone"); err != ErrGone {
		t.Errorf("err = %v, want ErrGone", err)
	}
	if hits["/robots.txt"] != 1 {
		t.Errorf("robots.txt fetched %d times, want 1 (cached)", hits["/robots.txt"])
	}
}

func TestRobotsUnreachableIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	if _, err := New(srv.Client()).FetchPage(context.Background(), srv.URL+"/x"); err == nil {
		t.Fatal("a 5xx robots.txt must not allow crawling")
	}
}

const ldPage = `<html><head><title>Acme - Intern | Site</title>
<meta property="og:site_name" content="Acme Careers">
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[
 {"@type":"Organization","name":"Site"},
 {"@type":["JobPosting"],"title":"Backend Intern","description":"<p>Build things</p>","datePosted":"2026-11-01",
  "validThrough":"2026-12-31T23:59:59+03:00","employmentType":["INTERN","PART_TIME"],
  "hiringOrganization":{"@type":"Organization","name":"Acme","url":"https://acme.test"},
  "jobLocation":[{"@type":"Place","address":{"addressLocality":"Ankara","addressCountry":"TR"}}],
  "identifier":{"@type":"PropertyValue","value":"42"},"jobLocationType":"TELECOMMUTE"}]}</script>
<script>var x = {"@type":"JobPosting"}</script></head>
<body><nav>Menu Home</nav><main><h1>Backend Intern</h1><p>Build <b>things</b> with Go.</p><ul><li>One</li><li>Two</li></ul></main><footer>Copyright</footer></body></html>`

func TestParseJobPostings(t *testing.T) {
	jps := ParseJobPostings(ldPage)
	if len(jps) != 1 {
		t.Fatalf("got %d postings", len(jps))
	}
	jp := jps[0]
	if jp.Title != "Backend Intern" || jp.OrgName != "Acme" || jp.Identifier != "42" || !jp.Remote ||
		jp.ValidThrough != "2026-12-31T23:59:59+03:00" || len(jp.Employment) != 2 || jp.Employment[0] != "INTERN" ||
		len(jp.Locations) != 1 || jp.Locations[0].City != "Ankara" || jp.Locations[0].Country != "TR" {
		t.Errorf("jp = %+v", jp)
	}
	if len(ParseJobPostings("<html>no ld</html>")) != 0 {
		t.Error("page without JSON-LD must yield nothing")
	}
}

func TestReadableText(t *testing.T) {
	meta, text := ReadableText(ldPage)
	if meta.Title != "Acme - Intern | Site" || meta.H1 != "Backend Intern" || meta.SiteName != "Acme Careers" {
		t.Errorf("meta = %+v", meta)
	}
	if strings.Contains(text, "Menu") || strings.Contains(text, "Copyright") || strings.Contains(text, "var x") {
		t.Errorf("boilerplate leaked: %q", text)
	}
	if !strings.Contains(text, "Build things with Go.") || !strings.Contains(text, "One\nTwo") {
		t.Errorf("text = %q", text)
	}
}

func TestValidHTTPURL(t *testing.T) {
	if u, ok := ValidHTTPURL(" https://a.test/x#frag "); !ok || u != "https://a.test/x" {
		t.Errorf("got %q %v", u, ok)
	}
	for _, bad := range []string{"", "ftp://a", "javascript:alert(1)", "a.test/x", "http://"} {
		if _, ok := ValidHTTPURL(bad); ok {
			t.Errorf("%q must be invalid", bad)
		}
	}
}
