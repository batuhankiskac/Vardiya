package webfetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestBughuntR20Unicode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("internal secret"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	for _, h := range []string{"１２７.0.0.1", "127。0。0。1", "ｌocalhost", "①27.0.0.1"} {
		raw := "http://" + h + ":" + u.Port() + "/x"
		c, ok := ValidHTTPURL(raw)
		if !ok {
			t.Logf("%s refused", h)
			continue
		}
		pg, err := New(&http.Client{}).FetchPage(context.Background(), c)
		if err == nil && strings.Contains(pg.HTML, "secret") {
			t.Errorf("%s reached loopback", h)
		} else {
			t.Logf("%s: %v", h, err)
		}
	}
}
