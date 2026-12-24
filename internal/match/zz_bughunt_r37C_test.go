package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A posting is open until the end of its last day where the user is.
func TestBughuntR37CDeadlineLastDayAbroad(t *testing.T) {
	for _, z := range []struct {
		name string
		off  int
	}{{"Baku", 4}, {"Istanbul", 3}, {"London", 0}, {"New York", -5}, {"Los Angeles", -8}} {
		loc := time.FixedZone(z.name, z.off*3600)
		for _, d := range []string{"2026-12-31T20:59:59Z", "2026-12-31T00:00:00Z"} {
			j := model.Job{DeadlineAt: d}
			if v, why := checkDeadline(j, time.Date(2026, 12, 31, 22, 0, 0, 0, loc)); v != pass {
				t.Errorf("%s %s: last evening = %v %s", z.name, d, v, why)
			}
			if v, _ := checkDeadline(j, time.Date(2027, 1, 1, 0, 30, 0, 0, loc)); v != fail {
				t.Errorf("%s %s: next day = %v", z.name, d, v)
			}
		}
	}
	ny := time.FixedZone("New York", -5*3600)
	if v, _ := checkDeadline(model.Job{DeadlineAt: "2026-12-31T17:00:00Z"}, time.Date(2026, 12, 31, 13, 0, 0, 0, ny)); v != fail {
		t.Error("a deadline with a time is that time")
	}
}
