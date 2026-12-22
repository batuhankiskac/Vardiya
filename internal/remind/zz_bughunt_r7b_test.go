package remind

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A date-only deadline is 23:59:59 Turkish time, so its 24 h lead is reached
// inside the default quiet hours and is delivered at 08:00 on the last day.
func TestBughuntR7BLastDaySaysOneDayLeft(t *testing.T) {
	tr := time.FixedZone("TRT", 3*3600)
	dl := model.EndOfDay(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	st := &fakeStore{seen: map[string]bool{}, jobs: []model.TrackedJob{
		{ID: 1, Title: "Stajyer", Company: "Acme", State: model.StateSaved, Deadline: model.FormatTime(dl)}}}
	for now := time.Date(2026, 12, 16, 0, 0, 0, 0, tr); now.Before(dl); now = now.Add(5 * time.Minute) {
		_, got := run(t, st, now, DefaultConfig())
		for _, c := range got {
			left := dl.Sub(now)
			t.Logf("%s: %q, really left %s", now.Format("02.01 15:04"), c.Title, left.Round(time.Minute))
			if strings.Contains(c.Title, "1 gün") && now.Day() == 20 {
				t.Errorf("on the last day (%s left) the reminder says %q", left.Round(time.Minute), c.Title)
			}
		}
	}
}
