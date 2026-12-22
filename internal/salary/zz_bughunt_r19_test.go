package salary

import (
	"strings"
	"testing"
	"time"
)

// A source may put a whole posting in its pay field; it is parsed while the
// store's only connection is held, and again at every start when unreadable.
func TestBughuntR19LongText(t *testing.T) {
	start := time.Now()
	Parse(strings.Repeat("2027 mezun 50.000 TL ", 5000))
	if d := time.Since(start); d > time.Second {
		t.Fatalf("105 KB of pay text took %v", d)
	}
}
