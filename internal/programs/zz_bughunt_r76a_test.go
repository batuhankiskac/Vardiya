package programs

import (
	"testing"
	"time"
)

// Round 76, reviewer A. A programme that opened in December without a known last day is
// open on 31 December and "upcoming" on 1 January when the site also gave the spring
// window with its last day, though that has not begun. Open at 544c10d.
func TestR76AOpenWindowGoesOnBeforeTheNextOne(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	at := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 10, 0, 0, 0, loc) }
	winter := Window{Year: 2026, Open: "2026-12-10", Confidence: Verified}
	spring := Window{Year: 2027, Open: "2027-03-01", Close: "2027-03-31", Confidence: Verified}
	springOpenOnly := Window{Year: 2027, Open: "2027-03-01", Confidence: Verified}
	for _, c := range []struct {
		name string
		ws   []Window
		now  time.Time
		want State
	}{
		{"5 January, the next one has a last day", []Window{winter, spring}, at(2027, 1, 5), StateOpen},
		// controls
		{"control: 31 December", []Window{winter, spring}, at(2026, 12, 31), StateOpen},
		{"control: the next one has no last day", []Window{winter, springOpenOnly}, at(2027, 1, 5), StateOpen},
		{"control: nothing known of the next one", []Window{winter}, at(2027, 1, 5), StateOpen},
		{"control: the next one is over", []Window{winter, spring}, at(2027, 4, 10), StateUpcoming},
		{"control: only the last day known, passed", []Window{winter, {Year: 2027, Close: "2027-01-31", Confidence: Verified}}, at(2027, 2, 10), StateUnknown},
	} {
		if w := NextWindow(Program{Windows: c.ws}, c.now); w.StateAt(c.now) != c.want {
			t.Errorf("%s: %q to %q is %s, want %s", c.name, w.Open, w.Close, w.StateAt(c.now), c.want)
		}
	}
}
