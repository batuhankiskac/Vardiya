package pipeline

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

type r28bSite map[string]string

func (s r28bSite) Do(r *http.Request) (*http.Response, error) {
	body, ok := s[r.URL.Path]
	code := 200
	if !ok {
		code = 404
	}
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// A hospital group has one page per branch, all titled "Nurse". The page has
// no structured data, so no city is known when it is added.
func TestBughuntR28BTwoPagesWithOneTitle(t *testing.T) {
	ctx := context.Background()
	p, st := setup(t, &fakeLLM{})
	page := func(city string) string {
		return `<h1>Nurse</h1><main><p>` + strings.Repeat("Our hospital in "+city+" is looking for a nurse. ", 4) + `</p></main>`
	}
	f := webfetch.New(r28bSite{"/jobs/11": page("Ankara"), "/jobs/12": page("Bursa")})
	const base = "https://hospital.example.com/jobs/"
	a, err := p.AddByURL(ctx, f, base+"11")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, a.JobID, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	b, err := p.AddByURL(ctx, f, base+"12")
	if err != nil {
		t.Fatal(err)
	}
	ja, err := st.GetJob(ctx, a.JobID)
	if err != nil {
		t.Fatal(err)
	}
	if a.JobID == b.JobID || !b.Created || !strings.Contains(ja.DescriptionText, "Ankara") || ja.URL != base+"11" {
		t.Errorf("second page: job %d created=%v; the saved job %d now is %s %q", b.JobID, b.Created, a.JobID, ja.URL, ja.DescriptionText)
	}
	for _, again := range []string{"11", "11?utm_source=mail&utm_campaign=x", "11#apply"} {
		if c, err := p.AddByURL(ctx, f, base+again); err != nil || c.JobID != a.JobID || c.Created {
			t.Errorf("%s: %+v %v, want job %d", again, c, err, a.JobID)
		}
	}
}

func TestBughuntR28BCountryUK(t *testing.T) {
	for in, want := range map[string]string{"UK": "GB", "uk": "GB", "GB": "GB", "TR": "TR", "United Kingdom": ""} {
		var e Extraction
		e.Country = &in
		if p, _ := BuildPatch(e, "Nurse wanted in Leeds", time.Now()); p.Country != want {
			t.Errorf("%q: country %q, want %q", in, p.Country, want)
		}
	}
}
