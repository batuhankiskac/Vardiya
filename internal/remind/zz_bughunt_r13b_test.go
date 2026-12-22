package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "7 and 14 days after applying, once on that day": an application without an
// answer stays in the tray's "Today: N reminders" for ever.
func TestBughuntR13BOldFollowUpsCountedToday(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	at := func(days int) string { return model.FormatTime(now.Add(-time.Duration(days)*24*time.Hour - time.Hour)) }
	for days, want := range map[int]int{6: 0, 7: 1, 10: 0, 14: 1, 15: 0, 60: 0} {
		jobs := []model.TrackedJob{{ID: 1, State: model.StateApplied, AppliedAt: at(days)}}
		if n := TodayCount(jobs, now, DefaultConfig()); n != want {
			t.Errorf("applied %d days ago: today = %d, want %d", days, n, want)
		}
	}
}
