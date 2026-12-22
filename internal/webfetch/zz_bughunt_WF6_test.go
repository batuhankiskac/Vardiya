package webfetch

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// wf6Client answers from a table through a real http.Client, so redirects run
// through the Fetcher's policy without any network.
type wf6Client struct{ http.Client }

func (c *wf6Client) SetRedirectPolicy(p func(*http.Request, []*http.Request) error) {
	c.CheckRedirect = p
}

type wf6RT map[string]string // URL -> body, or "-> URL" for a redirect

func (rt wf6RT) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := rt[r.URL.String()]
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Request: r}
	if to, redirect := strings.CutPrefix(body, "-> "); redirect {
		resp.StatusCode, body = 301, ""
		resp.Header.Set("Location", to)
	} else if !ok {
		resp.StatusCode = 404
	}
	resp.Body = io.NopCloser(strings.NewReader(body))
	return resp, nil
}

// WF-6 (regression of WF-1): robots.txt itself may redirect (RFC 9309 2.3.1.2).
// Re-checking robots.txt for a robots.txt hop recursed until the depth limit
// (same host) or applied "Disallow: /" to robots.txt itself, so every page of
// such a site was refused.
func TestBughuntWF6(t *testing.T) {
	cases := map[string]wf6RT{
		"same host": {
			"https://jobs.example.com/robots.txt":    "-> https://jobs.example.com/en/robots.txt",
			"https://jobs.example.com/en/robots.txt": "User-agent: *\nDisallow: /admin\n",
			"https://jobs.example.com/ilan/1":        "ILAN",
		},
		"to www with a restrictive file": {
			"https://jobs.example.com/robots.txt":     "-> https://www.jobs.example.com/robots.txt",
			"https://www.jobs.example.com/robots.txt": "User-agent: *\nDisallow: /\nAllow: /ilan/\n",
			"https://jobs.example.com/ilan/1":         "ILAN",
		},
	}
	for name, rt := range cases {
		t.Run(name, func(t *testing.T) {
			f := New(&wf6Client{http.Client{Transport: rt}})
			pg, err := f.FetchPage(context.Background(), "https://jobs.example.com/ilan/1")
			if err != nil || pg.HTML != "ILAN" {
				t.Fatalf("allowed page refused: %q %v", pg.HTML, err)
			}
		})
	}
	t.Run("robots.txt must not redirect to an internal host", func(t *testing.T) {
		f := New(&wf6Client{http.Client{Transport: wf6RT{
			"https://jobs.example.com/robots.txt": "-> http://127.0.0.1/robots.txt",
			"http://127.0.0.1/robots.txt":         "",
		}}})
		if _, err := f.Allowed(context.Background(), "https://jobs.example.com/ilan/1"); err == nil {
			t.Fatal("redirect to loopback followed")
		}
	})
}

// WF-7: address forms WF-2 missed: an IPv6 zone makes net.ParseIP fail, and
// the shared CGNAT range (RFC 6598, also a cloud metadata range) is not public.
func TestBughuntWF7(t *testing.T) {
	for _, u := range []string{"http://[fe80::1%25eth0]/", "http://[::1%25lo]/", "http://100.100.100.200/", "http://100.64.0.1/"} {
		if got, ok := ValidHTTPURL(u); ok {
			t.Errorf("ValidHTTPURL(%q) accepted as %q", u, got)
		}
	}
	for _, u := range []string{"http://100.63.0.1/", "http://100.128.0.1/", "https://[2606:4700::1111]/"} {
		if _, ok := ValidHTTPURL(u); !ok {
			t.Errorf("public address %q refused", u)
		}
	}
}

// WF-8: a robots.txt saved with a UTF-8 BOM lost its first User-agent line, and
// with it the whole group, so disallowed pages were fetched.
func TestBughuntWF8(t *testing.T) {
	r := parseRobots("\ufeffUser-agent: *\nDisallow: /private\n", "vardiya")
	if r.allowed("/private/x") {
		t.Error("Disallow ignored in a robots.txt with a BOM")
	}
}
