package collect

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// WF-5: the Collector's own HTTP client (built inline in New) must re-validate
// every redirect hop instead of following redirects blindly, and must refuse
// to dial non-public addresses at all (the SSRF/DNS-rebinding guard). Before
// FAZ 6A main.go injected webfetch's redirect policy via Options.ClientHook
// and the dial guard reached only pageClient; collect now installs both
// directly when it builds the client (the in-package test import cycle that
// forced the setter wiring is broken), so the default client is guarded with
// no wiring here — which is exactly what these subtests pin down.
func newWF5Collector() *Collector {
	return New(nil, nil, Options{MinInterval: time.Millisecond})
}

// routeAll returns a transport that dials srv regardless of the address in
// the URL, so a test can use public-looking hostnames against one local
// server without real DNS or network. It replaces the guarded transport on
// purpose: the redirect subtests exercise the per-hop redirect policy, not
// the dial guard (which has its own subtest below, with no override).
func routeAll(srv *httptest.Server) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}
}

func TestBughuntWF5(t *testing.T) {
	t.Run("redirect to loopback is refused", func(t *testing.T) {
		// One local server answers every host and routeAll sends every dial
		// to it, so the dial guard is out of the picture and the per-hop
		// redirect policy itself is what must refuse the hop to the loopback
		// literal. Were the policy absent, the redirect would be followed and
		// the internal content fetched — the assertion below would fail.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host == "boards.example.com" && r.URL.Path == "/board" {
				http.Redirect(w, r, "http://127.0.0.1:9/secret", http.StatusFound)
				return
			}
			// Any other host — including the loopback redirect target, were it
			// ever dialed — holds data that must never reach the app.
			w.Write([]byte("INTERNAL-ONLY-CONTENT"))
		}))
		defer srv.Close()

		c := newWF5Collector()
		c.client.(*politeClient).http.Transport = routeAll(srv)

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://boards.example.com/board", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("collector's default client followed a 302 to loopback and fetched it: status %d, body %q",
				resp.StatusCode, body)
		}
	})

	t.Run("legitimate public redirect is still followed", func(t *testing.T) {
		// One local server answers for two public-looking hostnames; routeAll
		// sends every dial to it, so no real DNS or network is involved.
		// webfetch.ValidHTTPURL checks hostnames, not resolved addresses, so
		// "public.example.com" passes the public-URL check while still being
		// served by this test server.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Host {
			case "boards.example.com":
				switch r.URL.Path {
				case "/board":
					http.Redirect(w, r, "http://public.example.com/landing", http.StatusFound)
				case "/robots.txt":
					w.Write([]byte("User-agent: *\nAllow: /\n"))
				default:
					http.NotFound(w, r)
				}
			case "public.example.com":
				switch r.URL.Path {
				case "/robots.txt":
					w.Write([]byte("User-agent: *\nAllow: /\n"))
				case "/landing":
					w.Write([]byte("LEGIT-CONTENT"))
				default:
					http.NotFound(w, r)
				}
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		c := newWF5Collector()
		// Route every dial (board fetch, redirect hop, robots.txt re-check)
		// to the test server regardless of the hostname in the URL.
		c.client.(*politeClient).http.Transport = routeAll(srv)

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://boards.example.com/board", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.client.Do(req)
		if err != nil {
			t.Fatalf("legitimate public redirect (allowing robots.txt on the target host) was refused: %v", err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "LEGIT-CONTENT") {
			t.Fatalf("legitimate public redirect not followed: status %d, body %q", resp.StatusCode, body)
		}
	})

	t.Run("dial guard refuses non-public addresses", func(t *testing.T) {
		// The default client, unmodified — no transport override: the SSRF
		// dial guard must refuse loopback (a live httptest server, so the
		// refusal cannot be mistaken for a closed port) and private/metadata
		// literals before any connection is opened. This is the FAZ 6A
		// residual closure: the collector's own client used to be unguarded.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("INTERNAL-ONLY-CONTENT"))
		}))
		defer srv.Close()

		c := newWF5Collector()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("collector's default client dialed loopback %s and fetched it (body %q): the SSRF dial guard is not installed", srv.URL, body)
		}
		if !strings.Contains(err.Error(), "not a public address") {
			t.Fatalf("loopback dial err = %v, want the dial guard's not-a-public-address refusal", err)
		}
		for _, u := range []string{"http://192.168.1.1:1/", "http://10.0.0.5:1/", "http://169.254.169.254:1/latest-meta-data", "http://[::1]:1/"} {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.client.Do(req); err == nil || !strings.Contains(err.Error(), "not a public address") {
				t.Errorf("GET %s err = %v, want a not-a-public-address refusal", u, err)
			}
		}
	})
}

// The exported production client (main.go's pageClient, the cmd dev tools)
// carries the same guard: NewPoliteClient installs it at construction, no
// setter wiring needed anymore.
func TestBughuntWF5PoliteClientGuarded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("INTERNAL-ONLY-CONTENT"))
	}))
	defer srv.Close()

	pc := NewPoliteClient(time.Millisecond, nil, 5*time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := pc.Do(req)
	if err == nil {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("NewPoliteClient dialed loopback %s and fetched it (body %q): the SSRF dial guard is not installed", srv.URL, body)
	}
	if !strings.Contains(err.Error(), "not a public address") {
		t.Fatalf("err = %v, want the dial guard's not-a-public-address refusal", err)
	}
}
