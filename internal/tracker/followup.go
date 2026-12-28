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

// followUpMaxDays: a reminder that comes later than this helps nobody, and all
// old applications would be announced at once when reminders are switched on.
const followUpMaxDays = 30

// StepAhead reports whether the next step of a job is still to come. One left at
// 00:00 has no time and is ahead until the end of its day.
func StepAhead(j model.TrackedJob, now time.Time) bool {
	at := model.ParseTime(j.NextActionAt)
	return !at.IsZero() && model.DeadlineEnd(at, now.Location()).After(now)
}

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
		if StepAhead(j, now) {
			continue
		}
		elapsed := now.Sub(applied)
		if elapsed < 0 || elapsed > followUpMaxDays*24*time.Hour {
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
		passed := int(elapsed / (24 * time.Hour)) // more than the milestone when the app was closed
		out = append(out, Notice{
			Key:   fmt.Sprintf(model.NoticeFollowUpPrefix+"%d:%s:%d", j.ID, j.AppliedAt, milestone),
			Title: i18n.L("remind.followUp.title", passed),
			Body: i18n.L("remind.followUp.body",
				j.Company, j.Title, passed),
			JobID: j.ID,
			Days:  passed,
		})
	}
	return out
}
