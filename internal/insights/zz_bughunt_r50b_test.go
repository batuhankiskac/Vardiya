// file: internal/insights/zz_bughunt_r50b_test.go
package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// "Closing soon" and the deadlines of the tracker agree on the last day.
func TestR50ClosingSoonOnTheLastDay(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, loc)
	for _, c := range []struct {
		name, at string
		want     int
	}{
		{"date of the posting", "2027-03-10T20:59:59Z", 1},
		{"own deadline with a time to come", model.FormatTime(time.Date(2027, 3, 10, 17, 0, 0, 0, loc)), 1},
		{"own deadline tomorrow, no time", model.FormatTime(time.Date(2027, 3, 11, 0, 0, 0, 0, loc)), 1},
		{"own deadline yesterday, no time", model.FormatTime(time.Date(2027, 3, 9, 0, 0, 0, 0, loc)), 0},
		{"own deadline today, no time", model.FormatTime(time.Date(2027, 3, 10, 0, 0, 0, 0, loc)), 1},
	} {
		g := tracker.Group(tracker.Items([]model.TrackedJob{{ID: 1, State: model.StateSaved, Deadline: c.at}}), now)
		if n := len(g.Today) + len(g.Week); n != c.want {
			t.Fatalf("%s: tracker shows %d", c.name, n)
		}
		if rep := Market([]store.InsightRow{{ID: 1, UserState: "saved", DeadlineAt: c.at}}, now); rep.ClosingSoon != c.want {
			t.Errorf("%s: closing soon = %d, the tracker shows %d", c.name, rep.ClosingSoon, c.want)
		}
	}
}
