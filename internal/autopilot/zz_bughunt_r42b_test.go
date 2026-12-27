package autopilot

import (
	"strings"
	"testing"
)

func TestH42DigestMarkdownEscapes(t *testing.T) {
	d := Digest{TopMatches: []MatchItem{{Company: "Acme <img src=https://x.example/p.gif>", Title: "Developer <m/f/d>", Score: 90, Verdict: "Uygun.\n## Sahte başlık"}}}
	md := d.Markdown()
	for _, bad := range []string{" <img ", " <m/f/d>", "\n## Sahte başlık"} {
		if strings.Contains(md, bad) {
			t.Errorf("raw %q in the Markdown digest", bad)
		}
	}
}
