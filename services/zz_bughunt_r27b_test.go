package services

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A backup made while the clock was wrong (a year ahead) must not stop all
// backups for a year.
func TestBughuntR27BAutoBackupLastInFuture(t *testing.T) {
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		last time.Time
		want bool
	}{{now.Add(-23 * time.Hour), false}, {now.Add(-24 * time.Hour), true}, {now.AddDate(1, 0, 0), true}, {now, false}} {
		if got := AutoBackupDue(model.FormatTime(c.last), 24, now); got != c.want {
			t.Errorf("last %v: due = %v, want %v", c.last, got, c.want)
		}
	}
}
