package webfetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// wf1Client is a minimal sources.Doer that accepts a redirect policy, the
// same contract collect.PoliteClient implements. The test deliberately does
// NOT build the client through collect.NewPoliteClient: this file is an
// in-package webfetch test, and importing collect here would make collect
// unable to import webfetch (test import cycle) — the cycle FAZ 6A broke at
// the root. The production wiring (polite client + this policy + the dial
// guard, all installed inside collect now) is covered by collect's WF-5 test.
type wf1Client struct{ *http.Client }

func (c *wf1Client) SetRedirectPolicy(p func(*http.Request, []*http.Request) error) {
	c.CheckRedirect = p
}

// WF-1: a page whose robots.txt allows fetching must not be able to 302 the
// production client to a different host whose robots.txt disallows everything
// (or which is an internal address). The redirect target's robots.txt must be
// re-checked (or the cross-host redirect refused) before its content is
// returned. Exercises the production wiring shape: a client that accepts a
// redirect policy -> webfetch.New installs the per-hop policy on it.
func TestBughuntWF1(t *testing.T) {
	// "Internal" host: robots.txt disallows everything; /secret holds data that
	// must never reach the app.
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Write([]byte("User-agent: *\nDisallow: /\n"))
		case "/secret":
			w.Write([]byte("INTERNAL-ONLY-CONTENT"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer internal.Close()

	// Public host: no robots.txt (404 => allow all); /page 302-redirects to the
	// internal host.
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			http.NotFound(w, r)
		case "/page":
			http.Redirect(w, r, internal.URL+"/secret", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer public.Close()

	client := &wf1Client{&http.Client{Timeout: 5 * time.Second}}
	f := New(client)

	pg, err := f.FetchPage(context.Background(), public.URL+"/page")
	if err == nil {
		t.Fatalf("FetchPage followed the cross-host redirect without re-checking the target host's robots.txt: got status %d, body %q (contains internal content: %v)",
			pg.Status, pg.HTML, strings.Contains(pg.HTML, "INTERNAL-ONLY-CONTENT"))
	}
}
