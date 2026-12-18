package tracker

import (
	"fmt"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Follow-up milestones (days after applying with no response yet).
const (
	FollowUpFirstDays  = 7
	FollowUpSecondDays = 14
)

// FollowUpNotices returns follow-up reminders for jobs still in "applied" at
// 7 and 14 days after AppliedAt. Only the highest reached milestone is emitted
// so a missed earlier check never wakes the user with two stale reminders at
// once. A future next-action skips the job (the user is already on it).
func FollowUpNotices(jobs []model.TrackedJob, now time.Time) []Notice {
	var out []Notice
	for _, j := range jobs {
		if j.State != model.StateApplied {
			continue
		}
		applied := model.ParseTime(j.AppliedAt)
		if applied.IsZero() {
			continue
		}
		if na := model.ParseTime(j.NextActionAt); !na.IsZero() && na.After(now) {
			continue
		}
		elapsed := now.Sub(applied)
		if elapsed < 0 {
			continue
		}
		milestone := 0
		for _, days := range []int{FollowUpFirstDays, FollowUpSecondDays} {
			if elapsed >= time.Duration(days)*24*time.Hour {
				milestone = days
			}
		}
		if milestone == 0 {
			continue
		}
		out = append(out, Notice{
			Key:   fmt.Sprintf("followup:%d:%s:%d", j.ID, j.AppliedAt, milestone),
			Title: fmt.Sprintf("Başvuru hatırlatması: %d gün oldu", milestone),
			Body: fmt.Sprintf("%s · %s — başvurunun üzerinden %d gün geçti, hâlâ yanıt yok.",
				j.Company, j.Title, milestone),
		})
	}
	return out
}
