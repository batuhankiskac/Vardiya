package clip

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestClipServer(t *testing.T) {
	token := NewToken()
	if len(token) != 32 || token == NewToken() {
		t.Fatalf("token = %q", token)
	}
	var got []Page
	s, host, err := Start(0, token, func(_ context.Context, p Page) (Added, error) {
		if p.URL == "bad" {
			return Added{}, errors.New("ilan metni yok")
		}
		got = append(got, p)
		return Added{Title: "Hemşire", Company: "Örnek", Created: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if !strings.HasPrefix(host, "127.0.0.1:") {
		t.Fatalf("listens on %s", host)
	}

	const ext = "chrome-extension://abcdefghijklmnop"
	page := `{"url":"https://example.com/ilan","html":"<h1>Hemşire</h1>"}`
	cases := []struct {
		name, method, path, host, origin, token, body string
		status                                        int
		want                                          string
	}{
		{"accepted", "POST", "/clip", host, ext, token, page, 200, `"title":"Hemşire"`},
		{"firefox", "POST", "/clip", host, "moz-extension://1234", token, page, 200, `"created":true`},
		{"unreadable page", "POST", "/clip", host, ext, token, `{"url":"bad"}`, 422, "ilan metni yok"},
		{"website", "POST", "/clip", host, "https://evil.example", token, page, 403, "origin"},
		{"no origin", "POST", "/clip", host, "", token, page, 403, "origin"},
		{"look-alike origin", "POST", "/clip", host, "https://chrome-extension.example", token, page, 403, "origin"},
		{"rebound name", "POST", "/clip", "evil.example:47821", ext, token, page, 403, "host"},
		{"wrong token", "POST", "/clip", host, ext, strings.Repeat("0", 32), page, 401, "token"},
		{"no token", "POST", "/clip", host, ext, "", page, 401, "token"},
		{"preflight", "OPTIONS", "/clip", host, "https://evil.example", "", "", 403, "origin"},
		{"read", "GET", "/clip", host, ext, token, "", 405, "method"},
		{"other path", "POST", "/", host, ext, token, page, 404, "path"},
		{"not JSON", "POST", "/clip", host, ext, token, "x", 400, "body"},
		{"too large", "POST", "/clip", host, ext, token, `{"html":"` + strings.Repeat("a", maxBody) + `"}`, 413, "size"},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, "http://"+host+c.path, strings.NewReader(c.body))
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.token != "" {
			req.Header.Set(TokenHeader, c.token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != c.status || !strings.Contains(string(b), c.want) {
			t.Errorf("%s: %d %s, want %d %s", c.name, res.StatusCode, b, c.status, c.want)
		}
		for k := range res.Header {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("%s: %s is sent", c.name, k)
			}
		}
	}
	if len(got) != 2 {
		t.Errorf("%d pages were stored, want 2", len(got))
	}
}

// Without a token nothing is accepted, not even an empty one.
func TestEmptyTokenAcceptsNothing(t *testing.T) {
	s, host, err := Start(0, "", func(context.Context, Page) (Added, error) {
		t.Error("stored")
		return Added{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	req, _ := http.NewRequest("POST", "http://"+host+"/clip", strings.NewReader("{}"))
	req.Header.Set("Origin", "moz-extension://1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status %d", res.StatusCode)
	}
}
