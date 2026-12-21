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

	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// WF-5: the Collector's own HTTP client (built inline in New) must re-validate
// every redirect hop instead of following redirects blindly. main.go gives
// pageClient a per-hop redirect policy via webfetch.New, but the collector's
// client never passed through it, so a board that answers 302 -> an internal
// (loopback/private) address was fetched and its content stored.
//
// newWF5Collector mirrors how production (main.go) builds the collector,
// including the ClientHook that installs webfetch's per-hop redirect policy
// on the collector's own client (WF-5).
func newWF5Collector() *Collector {
	return New(nil, nil, Options{
		MinInterval: time.Millisecond,
		ClientHook:  func(d sources.Doer) { _ = webfetch.New(d) },
	})
}

func TestBughuntWF5(t *testing.T) {
	t.Run("redirect to loopback is refused", func(t *testing.T) {
		// "Internal" target: loopback only, holds data that must never reach
		// the app.
		internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("INTERNAL-ONLY-CONTENT"))
		}))
		defer internal.Close()

		// Origin board: 302s every fetch to the internal target.
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, internal.URL+"/", http.StatusFound)
		}))
		defer origin.Close()

		c := newWF5Collector()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, origin.URL+"/board", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("collector's default client followed a 302 to loopback %s and fetched it: status %d, body %q",
				internal.URL, resp.StatusCode, body)
		}
	})

	t.Run("legitimate public redirect is still followed", func(t *testing.T) {
		// One local server answers for two public-looking hostnames; the
		// transport override below routes every dial to it, so no real DNS or
		// network is involved. webfetch.ValidHTTPURL checks hostnames, not
		// resolved addresses, so "public.example.com" passes the public-URL
		// check while still being served by this test server.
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
		pc := c.client.(*politeClient)
		pc.http.Transport = &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
			},
		}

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
}
