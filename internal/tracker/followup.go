package tracker

import (
	"fmt"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Follow-up milestones (days after applying with no response yet).
const (
	FollowUpFirstDays  = 7
	FollowUpSecondDays = 14
)

// FollowUpMilestones lists the follow-up milestones in days, ascending. It is
// the single source for iteration sites; per-milestone guards stay local.
var FollowUpMilestones = []int{FollowUpFirstDays, FollowUpSecondDays}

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
		for _, days := range FollowUpMilestones {
			if elapsed >= time.Duration(days)*24*time.Hour {
				milestone = days
			}
		}
		if milestone == 0 {
			continue
		}
		out = append(out, Notice{
			Key:   fmt.Sprintf(model.NoticeFollowUpPrefix+"%d:%s:%d", j.ID, j.AppliedAt, milestone),
			Title: i18n.L("remind.followUp.title", milestone),
			Body: i18n.L("remind.followUp.body",
				j.Company, j.Title, milestone),
			JobID: j.ID,
			Days:  milestone,
		})
	}
	return out
}
