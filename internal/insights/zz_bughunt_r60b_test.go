package insights

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Closing soon: deadline within 14 days" next to a list that counts whole days.
func TestR60BClosingSoonCountsTheLastDay(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, loc)
	for _, c := range []struct{ days, want int }{{0, 1}, {13, 1}, {14, 1}, {15, 0}} {
		at := time.Date(2026, 12, 16+c.days, 23, 59, 59, 0, loc)
		rep := Market([]store.InsightRow{{ID: 1, Title: "Nurse", FirstSeenAt: model.FormatTime(now), DeadlineAt: model.FormatTime(at)}}, now)
		if rep.ClosingSoon != c.want {
			t.Errorf("deadline in %d days: counted %d, want %d", c.days, rep.ClosingSoon, c.want)
		}
	}
}
