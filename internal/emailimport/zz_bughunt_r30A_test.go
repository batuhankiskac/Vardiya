package emailimport

import (
	"os"
	"strings"
	"testing"
)

// A detail that switches "unfortunately" off (a missing file, "yet", a time)
// must not hide a plain no to the reader, and a delay or an everyday "Kolay
// gelsin" is no rejection.
func TestBughuntR30AMails(t *testing.T) {
	b, err := os.ReadFile("testdata/responses_r30.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.SplitN(line, "|", 3)
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: p[1], Text: strings.ReplaceAll(p[2], `\n`, "\n")})
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got != p[0] {
			t.Errorf("got %s, want %s: %s | %s", got, p[0], p[1], p[2])
		}
	}
}
