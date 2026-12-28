package programs

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 77, reviewer A. From R76A-5: while the window of December (no last day) goes on, a
// tracked programme gives no notice before the stated opening in March, and the window the
// calendar takes (services/tracker.go) has no last day. Both were right at eba8dbe.
func TestR77ANextStatedWindowIsAnnounced(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	at := func(m, d int) time.Time { return time.Date(2027, time.Month(m), d, 10, 0, 0, 0, loc) }
	winter := Window{Year: 2026, Open: "2026-12-10", Confidence: Verified}
	spring := Window{Year: 2027, Open: "2027-03-01", Close: "2027-03-31", Confidence: Verified}
	for _, c := range []struct {
		name string
		ws   []Window
		now  time.Time
		want bool
	}{
		{"nine days before, December's still goes on", []Window{winter, spring}, at(2, 20), true},
		// controls
		{"control: only the spring window is known", []Window{spring}, at(2, 20), true},
		{"control: December's has a last day", []Window{{Year: 2026, Open: "2026-12-10", Close: "2026-12-31", Confidence: Verified}, spring}, at(2, 20), true},
		{"control: far before the lead time", []Window{winter, spring}, at(1, 5), false},
		{"control: nothing known of the next one", []Window{winter}, at(2, 20), false},
	} {
		got := false
		for _, n := range Reminders([]Tracked{{Program: Program{ID: 7, Windows: c.ws}, Tracking: Tracking{Tracked: true}}}, c.now) {
			got = got || strings.HasPrefix(n.Key, model.NoticeProgramLeadPrefix) && strings.HasSuffix(n.Key, "2027-03-01")
		}
		if got != c.want {
			t.Errorf("%s: notice before the opening %v, want %v", c.name, got, c.want)
		}
	}
}
