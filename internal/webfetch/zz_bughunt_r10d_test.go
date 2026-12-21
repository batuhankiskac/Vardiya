package webfetch

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

type r10dDoer struct{ ctype, body string }

func (d r10dDoer) Do(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "robots.txt") {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(d.body)), Header: http.Header{"Content-Type": {d.ctype}}}, nil
}

// Older Turkish sites are not UTF-8; "add by URL" stored unreadable letters.
func TestBughuntR10DPageCharset(t *testing.T) {
	const title = "Satış Danışmanı İstanbul şğ"
	old, err := charmap.ISO8859_9.NewEncoder().String(title)
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]r10dDoer{
		"header":     {"text/html; charset=iso-8859-9", "<title>" + old + "</title>"},
		"meta":       {"text/html", `<head><meta charset="windows-1254"><title>` + old + "</title>"},
		"undeclared": {"text/html", "<title>" + old + "</title>"},
		"utf-8":      {"text/html", "<title>" + title + "</title>"},
		"mislabeled": {"text/html; charset=iso-8859-9", "<title>" + title + "</title>"},
	} {
		pg, err := New(d).FetchPage(context.Background(), "https://example.com/job")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(pg.HTML, title) {
			t.Errorf("%s: %q", name, pg.HTML)
		}
	}
}
