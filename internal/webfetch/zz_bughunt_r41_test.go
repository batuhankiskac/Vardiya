package webfetch

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/http/httpproxy"
)

func TestH41ProxyAddressInOtherLetters(t *testing.T) {
	var direct []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.IsAbs() {
			direct = append(direct, r.Host+r.URL.String())
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	pf := (&httpproxy.Config{HTTPProxy: srv.URL}).ProxyFunc() // what http.ProxyFromEnvironment runs
	g := &dialGuard{lookup: func(context.Context, string) ([]net.IP, error) { return nil, errors.New("no such host") }, dial: (&net.Dialer{}).DialContext}
	tr := &http.Transport{DialContext: g.DialContext, Proxy: g.proxyFunc(func(r *http.Request) (*url.URL, error) { return pf(r.URL) })}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr}
	resp, err := c.Get("http://jobs.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, h := range []string{"127.0.0.1", "１２７.0.0.1", "127。0.0.1"} {
		if resp, err := c.Get("http://" + h + strings.TrimPrefix(srv.URL, "http://127.0.0.1") + "/admin"); err == nil {
			resp.Body.Close()
			t.Errorf("%s: the proxy itself was fetched: %v", h, direct)
		}
	}
}

func TestH41OneFailedLookup(t *testing.T) {
	n := 0
	c, seen := proxiedClient(t, func(context.Context, string) ([]net.IP, error) {
		if n++; n == 1 {
			return nil, &net.DNSError{Err: "server misbehaving", IsTemporary: true}
		}
		return []net.IP{net.ParseIP("10.0.0.5")}, nil
	})
	for range 3 {
		if resp, err := c.Get("http://intranet.example.com/"); err == nil {
			resp.Body.Close()
		}
	}
	if len(*seen) > 1 {
		t.Errorf("private host reached %d times through the proxy, %d lookups", len(*seen), n)
	}
}
