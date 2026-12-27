// file: internal/tracker/zz_bughunt_r50b_test.go
package tracker

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A deadline without a time is that day in every time zone (TR-6), also the one
// the user picked.
func TestR50OwnDateStaysOnItsDay(t *testing.T) {
	home := time.FixedZone("Istanbul", 3*3600)
	const own = "2027-03-10T20:59:59Z" // what TrackingBox stores since round 50 for a time left at 00:00
	for _, c := range []struct {
		name, at string
		loc      *time.Location
	}{
		{"posting, Istanbul", "2027-03-10T20:59:59Z", home},
		{"posting, Berlin", "2027-03-10T20:59:59Z", time.FixedZone("Berlin", 3600)},
		{"own, Istanbul", own, home},
		{"own, Berlin", own, time.FixedZone("Berlin", 3600)},
	} {
		now := time.Date(2027, 3, 10, 9, 0, 0, 0, c.loc)
		g := Group(Items([]model.TrackedJob{{ID: 1, State: model.StateSaved, Deadline: c.at}}), now)
		if len(g.Today) != 1 {
			t.Errorf("%s: on 10 March overdue=%d today=%d, want today", c.name, len(g.Overdue), len(g.Today))
		}
	}
}
