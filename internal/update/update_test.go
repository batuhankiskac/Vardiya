package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"0.7.0", "v0.8.0", -1, true},
		{"0.10.0", "0.9.9", 1, true},
		{"1.0.0", "1.0.0", 0, true},
		{"1.0", "1.0.0", 0, true},
		{"1.0.0-beta.1", "1.0.0", -1, true},
		{"1.0.0", "1.0.0-rc1", 1, true},
		{"1.2.3+build5", "1.2.3", 0, true},
		{"0.7.0", "nightly", 0, false},
		{"", "1.0.0", 0, false},
		{"1.2.3.4", "1.2.3", 0, false},
	}
	for _, c := range cases {
		got, ok := Compare(c.a, c.b)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Compare(%q,%q) = %d,%v want %d,%v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func serve(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
}

func TestCheck(t *testing.T) {
	now := time.Now()
	long := strings.Repeat("a", 900)
	srv := serve(200, `{"tag_name":"v0.9.0","body":"## Yenilikler\r\n- Hatırlatmalar\n\n`+long+`","html_url":"https://github.com/batuhankiskac/Vardiya/releases/tag/v0.9.0"}`)
	defer srv.Close()
	r := Check(context.Background(), srv.Client(), srv.URL, "0.8.0", now)
	if r.Status != StatusAvailable || r.Latest != "0.9.0" || r.URL == "" {
		t.Fatalf("unexpected %+v", r)
	}
	if !strings.HasPrefix(r.Notes, "Yenilikler\n- Hatırlatmalar") || len([]rune(r.Notes)) > notesLimit+1 {
		t.Fatalf("bad excerpt %q", r.Notes)
	}
	if r := Check(context.Background(), srv.Client(), srv.URL, "0.9.0", now); r.Status != StatusUpToDate {
		t.Fatalf("same version: %+v", r)
	}
	if r := Check(context.Background(), srv.Client(), srv.URL, "1.0.0", now); r.Status != StatusUpToDate {
		t.Fatalf("newer local: %+v", r)
	}
}

func TestCheckQuietFailures(t *testing.T) {
	now := time.Now()
	for name, srv := range map[string]*httptest.Server{
		"404":        serve(404, `{"message":"Not Found"}`),
		"rate limit": serve(403, `{}`),
		"bad json":   serve(200, `<html>`),
		"prerelease": serve(200, `{"tag_name":"v9.0.0","prerelease":true}`),
		"bad tag":    serve(200, `{"tag_name":"nightly"}`),
	} {
		r := Check(context.Background(), srv.Client(), srv.URL, "0.8.0", now)
		srv.Close()
		if r.Status != StatusUnavailable {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := Check(context.Background(), nil, "http://127.0.0.1:1/x", "0.8.0", now); r.Status != StatusUnavailable {
		t.Errorf("offline: %+v", r)
	}
}

func TestEvilReleaseURLDropped(t *testing.T) {
	srv := serve(200, `{"tag_name":"v9.0.0","html_url":"https://evil.example/x"}`)
	defer srv.Close()
	if r := Check(context.Background(), srv.Client(), srv.URL, "0.8.0", time.Now()); r.Status != StatusAvailable || r.URL != "" {
		t.Fatalf("%+v", r)
	}
}
