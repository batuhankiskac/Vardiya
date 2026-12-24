package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestBughuntR37CClosingDaysInOtherZones(t *testing.T) {
	rows := []store.InsightRow{{ID: 1, Title: "Teacher", Company: "Acme", FirstSeenAt: "2026-12-20T08:00:00Z", DeadlineAt: "2026-12-31T20:59:59Z"}}
	for _, off := range []int{4, 3, 0, -5, -8} {
		loc := time.FixedZone("", off*3600)
		for day, want := range map[int]int{31: 0, 30: 1} {
			rep := Market(rows, time.Date(2026, 12, day, 18, 0, 0, 0, loc))
			if len(rep.Closing) != 1 || rep.Closing[0].DaysLeft != want {
				t.Errorf("UTC%+d, %d Dec: %+v, want %d days left", off, day, rep.Closing, want)
			}
		}
	}
}
