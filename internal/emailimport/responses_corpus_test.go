package emailimport

import (
	"os"
	"strings"
	"testing"
)

// The wording rules pull on each other: a phrase added for one mail easily
// turns another one around. testdata/responses.txt holds invented mails as
// "expected|subject|text". A missed outcome is tolerated up to a limit; a wrong
// one moves a tracked job to the wrong state and is listed here.
func TestResponseCorpus(t *testing.T) {
	const maxMissed = 30 // lower it when a rule gets better
	knownWrong := []string{
		"Başvurunuzun durumu değişti: Olumsuz.",
		"invite you for a 30 minute phone interview",
		"Our process: application review, interview, job offer.",
		"sadece kısa listeye kalan adaylarla görüşebiliyoruz",
	}
	b, err := os.ReadFile("testdata/responses.txt")
	if err != nil {
		t.Fatal(err)
	}
	missed := 0
next:
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n") {
		p := strings.SplitN(line, "|", 3)
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: p[1], Text: p[2]})
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got == p[0] {
			continue
		}
		for _, k := range knownWrong {
			if strings.Contains(p[2], k) {
				continue next
			}
		}
		if missed++; got != "none" {
			t.Errorf("got %s, want %s: %s | %s", got, p[0], p[1], p[2])
		}
	}
	if missed > maxMissed {
		t.Errorf("%d outcomes missed, at most %d before", missed, maxMissed)
	}
}
