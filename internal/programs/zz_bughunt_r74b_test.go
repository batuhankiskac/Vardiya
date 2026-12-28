package programs

import (
	"testing"
	"time"
)

// Round 74, reviewer B. A program that opened in December, last day not known, is still
// open in the first days of January, as one that opened in June is in July.
func TestR74BOpenOnlyWindowOverNewYear(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	for _, c := range []struct {
		name, open string
		now        time.Time
		want       string
		state      State
	}{
		{"opened 20 December, 2 January", "2026-12-20", time.Date(2027, 1, 2, 10, 0, 0, 0, loc), "2026-12-20", StateOpen},
		{"opened 31 December, 1 January", "2026-12-31", time.Date(2027, 1, 1, 10, 0, 0, 0, loc), "2026-12-31", StateOpen},
		{"control: same year", "2026-12-20", time.Date(2026, 12, 31, 10, 0, 0, 0, loc), "2026-12-20", StateOpen},
		{"control: June, 13 days on", "2026-06-20", time.Date(2026, 7, 3, 10, 0, 0, 0, loc), "2026-06-20", StateOpen},
		{"control: last January, next one is near", "2026-01-05", time.Date(2026, 12, 31, 10, 0, 0, 0, loc), "2027-01-05", StateUpcoming},
		{"control: last winter is over", "2026-12-20", time.Date(2027, 10, 1, 10, 0, 0, 0, loc), "2027-12-20", StateUpcoming},
	} {
		w := NextWindow(Program{Windows: []Window{{Year: 2026, Open: c.open, Confidence: Verified}}}, c.now)
		if w.Open != c.want || w.StateAt(c.now) != c.state {
			t.Errorf("%s: %s %s, want %s %s", c.name, w.Open, w.StateAt(c.now), c.want, c.state)
		}
	}
}
