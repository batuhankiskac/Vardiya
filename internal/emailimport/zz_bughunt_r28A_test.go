package emailimport

import (
	"os"
	"strings"
	"testing"
)

// Rejections in the many plain wordings people use after "unfortunately", also
// with a question at the end ("may we keep your CV?"), beside practical mails
// that use the same word and decide nothing. Round 27 had lost most of the first.
func TestBughuntR28AMails(t *testing.T) {
	b, err := os.ReadFile("testdata/responses_r28.txt")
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
