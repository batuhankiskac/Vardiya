package programs

import (
	"testing"
	"time"
)

// Round 75, reviewer A. This year's window has opened and closed; the one of last autumn,
// whose last day nobody knew, must not come back as open.
func TestR75AClosedWindowHidesTheOneBefore(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	autumn := Window{Year: 2026, Open: "2026-10-01", Confidence: Verified}
	winter := Window{Year: 2027, Open: "2027-01-10", Close: "2027-01-31", Confidence: Verified}
	for _, c := range []struct {
		name string
		ws   []Window
		now  time.Time
		want State
	}{
		{"this year's closed ten days ago", []Window{autumn, winter}, time.Date(2027, 2, 10, 10, 0, 0, 0, loc), StateUpcoming},
		{"this year's, only its last day known, is over", []Window{autumn, {Year: 2027, Close: "2027-01-31", Confidence: Verified}}, time.Date(2027, 2, 10, 10, 0, 0, 0, loc), StateUpcoming},
		// controls
		{"control: this year's is open", []Window{autumn, winter}, time.Date(2027, 1, 20, 10, 0, 0, 0, loc), StateOpen},
		{"control: nothing known of this year", []Window{autumn}, time.Date(2027, 1, 2, 10, 0, 0, 0, loc), StateOpen},
		{"control: only this year's, closed", []Window{winter}, time.Date(2027, 2, 10, 10, 0, 0, 0, loc), StateUpcoming},
	} {
		if w := NextWindow(Program{Windows: c.ws}, c.now); (w.StateAt(c.now) == StateOpen) != (c.want == StateOpen) {
			t.Errorf("%s: %s to %q is %s, want %s", c.name, w.Open, w.Close, w.StateAt(c.now), c.want)
		}
	}
}
