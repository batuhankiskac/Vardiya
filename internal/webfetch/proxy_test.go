package webfetch

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// proxiedClient fetches through a local proxy that answers every request
// itself; lookup is the DNS of this machine.
func proxiedClient(t *testing.T, lookup func(context.Context, string) ([]net.IP, error)) (*http.Client, *[]string) {
	t.Helper()
	seen := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.URL.String())
		_, _ = io.WriteString(w, "via proxy")
	}))
	t.Cleanup(srv.Close)
	pu, _ := url.Parse(srv.URL)
	g := &dialGuard{lookup: lookup, dial: (&net.Dialer{}).DialContext}
	tr := &http.Transport{DialContext: g.DialContext}
	tr.Proxy = g.proxyFunc(func(r *http.Request) (*url.URL, error) {
		if r.URL.Host == pu.Host { // what NO_PROXY and loopback targets do
			return nil, nil
		}
		return pu, nil
	})
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr}, seen
}

func TestProxyOnLocalAddressIsUsed(t *testing.T) {
	for name, lookup := range map[string]func(context.Context, string) ([]net.IP, error){
		"public target":            func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("93.184.216.34")}, nil },
		"only the proxy knows DNS": func(context.Context, string) ([]net.IP, error) { return nil, errors.New("no such host") },
	} {
		t.Run(name, func(t *testing.T) {
			c, seen := proxiedClient(t, lookup)
			for range 2 {
				resp, err := c.Get("http://jobs.example.com/list")
				if err != nil {
					t.Fatal(err)
				}
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if string(b) != "via proxy" {
					t.Fatalf("body %q", b)
				}
			}
			if len(*seen) != 2 || (*seen)[0] != "http://jobs.example.com/list" {
				t.Fatalf("proxy saw %v", *seen)
			}
		})
	}
}

// A proxy must not become a way around the guard.
func TestProxyDoesNotOpenPrivateTargets(t *testing.T) {
	c, seen := proxiedClient(t, func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("10.0.0.5")}, nil })
	for _, u := range []string{"http://intranet.example.com/", "http://127.0.0.1:1/", "http://169.254.169.254/latest", "http://localhost/"} {
		if resp, err := c.Get(u); err == nil {
			resp.Body.Close()
			t.Errorf("%s was fetched", u)
		}
	}
	if len(*seen) != 0 {
		t.Fatalf("proxy saw %v", *seen)
	}
}

// The address the guard lets through for the proxy is no target of its own.
func TestProxyAddressIsNotATarget(t *testing.T) {
	c, seen := proxiedClient(t, func(context.Context, string) ([]net.IP, error) { return nil, errors.New("no such host") })
	resp, err := c.Get("http://jobs.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp, err := c.Get((*seen)[0]); err == nil {
		resp.Body.Close()
	}
	pu, _ := c.Transport.(*http.Transport).Proxy(&http.Request{URL: &url.URL{Scheme: "http", Host: "other.example.com"}})
	if resp, err := c.Get(pu.String()); err == nil {
		resp.Body.Close()
		t.Fatal("the proxy address was fetched as a page")
	}
}
