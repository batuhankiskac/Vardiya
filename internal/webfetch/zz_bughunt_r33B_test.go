package webfetch

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The resolvers of macOS, Windows and glibc read these as 127.0.0.1 and 10.0.0.1.
func TestBughuntR33BHexAddress(t *testing.T) {
	for _, u := range []string{"http://0x7f000001/", "http://0x7f.1/", "http://0X7F.0.0.1:8080/x", "http://127.0x1/", "http://0xa.0.0.1./"} {
		if _, ok := ValidHTTPURL(u); ok {
			t.Errorf("%s accepted", u)
		}
	}
	for _, u := range []string{"https://0x.org/", "https://0xabc.example.com/", "https://1.example.com/", "https://jobs.0xcafe.io/", "https://1a.de/", "https://8.8.8.8/", "https://firma.com.tr/"} {
		if _, ok := ValidHTTPURL(u); !ok {
			t.Errorf("%s refused", u)
		}
	}
}

// The limit is in bytes and must not cut a Turkish letter in half.
func TestBughuntR33BLongTextCut(t *testing.T) {
	_, text := ReadableText("<body><p>a" + strings.Repeat("ş", MaxTextChars) + "</p></body>")
	if !utf8.ValidString(text) || len(text) > MaxTextChars || len(text) < MaxTextChars-4 {
		t.Errorf("valid = %v, %d bytes", utf8.ValidString(text), len(text))
	}
}
