package quality

import (
	"strings"
	"testing"
	"time"
)

// A posting that is one long list of fees must not hold up the check: 10 KB took 18 s.
func TestR63LongFeeListIsQuick(t *testing.T) {
	text := strings.Repeat("kayıt ücreti, eğitim ücreti, ", 400)
	from := time.Now()
	suspicious(Job{Title: "Hemşire", Company: "Acme", Description: text})
	if d := time.Since(from); d > 5*time.Second {
		t.Errorf("%d bytes took %s", len(text), d)
	}
	if _, bad := suspicious(Job{Title: "Hemşire", Company: "Acme", Description: "Başvuru için kayıt ücreti, eğitim ücreti alınır."}); !bad {
		t.Error("control: a fee is asked for")
	}
}
