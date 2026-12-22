package webfetch

import (
	"strings"
	"testing"
)

// A UTF-8 page with one broken byte. The server names no charset and the
// <meta charset> comes after the first 1024 bytes.
func TestBughuntR11AOneBadByteInUTF8Page(t *testing.T) {
	page := "<html><head>" + strings.Repeat(`<script src="/a.js"></script>`, 50) + `<meta charset="utf-8"></head><body>Muhasebe Uzmanı, İstanbul` + "\xff</body></html>"
	if got := toUTF8([]byte(page), "text/html"); !strings.Contains(got, "Uzmanı, İstanbul") {
		t.Errorf("stored text: %q", got[strings.Index(got, "Muhasebe"):])
	}
}
