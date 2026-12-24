package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Applied at 22:30: the reminder falls into the quiet hours and is shown the
// next morning, when the tray says "Today: 0".
func TestBughuntR14ATodayAfterQuietHours(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	applied := time.Date(2026, 12, 14, 22, 30, 0, 0, loc)
	jobs := []model.TrackedJob{{ID: 1, State: model.StateApplied, AppliedAt: model.FormatTime(applied)}}
	most := 0
	for h := range 48 { // the 7th and the 8th day
		now := time.Date(2026, 12, 21, h, 0, 0, 0, loc)
		if DefaultConfig().InQuiet(now) {
			continue
		}
		if len(CandidatesIn(jobs, now, i18n.Default)) > 0 {
			most = max(most, TodayCount(jobs, now, DefaultConfig()))
		}
	}
	if most != 1 {
		t.Errorf("the reminder is sent but never counted in 'today' outside quiet hours")
	}
	morning := time.Date(2026, 12, 21, 9, 0, 0, 0, loc)
	if n := TodayCount(jobs, morning, DefaultConfig()); n != 1 {
		t.Errorf("morning of the 7th day: today = %d, want 1 (due later today)", n)
	}
}
