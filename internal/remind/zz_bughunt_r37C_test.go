package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The last day of a date-only deadline counts as today, and its reminder
// still comes in the evening, in every time zone.
func TestBughuntR37CLastDayInOtherZones(t *testing.T) {
	jobs := []model.TrackedJob{{ID: 2, Title: "Driver", Company: "Acme", State: model.StateSaved, Deadline: "2027-06-05T20:59:59Z"}}
	for _, z := range []struct {
		name string
		off  int
	}{{"Baku", 4}, {"Istanbul", 3}, {"New York", -4}, {"Los Angeles", -7}} {
		loc := time.FixedZone(z.name, z.off*3600)
		now := time.Date(2027, 6, 5, 18, 0, 0, 0, loc)
		c := CandidatesIn(jobs, now, "en")
		if len(c) != 1 || c[0].Title+" / "+c[0].Body != "Application deadline: 6 hours left / Acme · Driver (5 Jun)" {
			t.Errorf("%s: %+v", z.name, c)
		}
		if n := TodayCount(jobs, now, DefaultConfig()); n != 1 {
			t.Errorf("%s: today = %d, want 1", z.name, n)
		}
		if n := TodayCount(jobs, now.AddDate(0, 0, 1), DefaultConfig()); n != 0 {
			t.Errorf("%s: day after = %d, want 0", z.name, n)
		}
	}
}
