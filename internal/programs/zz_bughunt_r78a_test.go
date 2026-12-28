package programs

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 78, reviewer A. From R77A-4: `seen` is always false for the following window. The page
// closed in January and opened again early, ten days before the stated 1 March: the live
// notice said "open", the reminder says "expected to open in 9 days". No reminder at 4b6177f.
func TestR78AFollowingWindowOpenedEarly(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2027, 2, 20, 10, 0, 0, 0, loc)
	winter := Window{Year: 2026, Open: "2026-12-10", Confidence: Verified}
	spring := Window{Year: 2027, Open: "2027-03-01", Close: "2027-03-31", Confidence: Verified}
	open := func(d time.Time) Tracking {
		return Tracking{Tracked: true, Status: StatusOpen, ChangedAt: model.FormatTime(d), SeenAt: model.FormatTime(now), CheckedAt: model.FormatTime(now)}
	}
	for _, c := range []struct {
		name string
		ws   []Window
		tr   Tracking
		want bool
	}{
		{"opened again yesterday", []Window{winter, spring}, open(now.AddDate(0, 0, -1)), false},
		// controls
		{"control: open since December", []Window{winter, spring}, open(time.Date(2026, 12, 10, 9, 0, 0, 0, loc)), true},
		{"control: closed now", []Window{winter, spring}, Tracking{Tracked: true, Status: StatusClosed, ChangedAt: model.FormatTime(now.AddDate(0, -1, 0))}, true},
		{"control: only the spring window, opened early", []Window{spring}, open(now.AddDate(0, 0, -1)), false},
	} {
		got := false
		for _, n := range Reminders([]Tracked{{Program: Program{ID: 7, Windows: c.ws}, Tracking: c.tr}}, now) {
			got = got || strings.HasPrefix(n.Key, model.NoticeProgramLeadPrefix)
		}
		if got != c.want {
			t.Errorf("%s: notice before the opening %v, want %v", c.name, got, c.want)
		}
	}
}
