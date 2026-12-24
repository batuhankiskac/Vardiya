// Package tracker holds the pure tracker logic (deadline grouping, which
// notifications are due) and the Checker that sends them without repeating.
//
// Invariants:
//   - "Today" and "this week" are local calendar days: a deadline at 23:00 UTC
//     belongs to the user's next day in UTC+3.
//   - A notification key embeds the due time, so moving a deadline notifies
//     again but a re-check of the same deadline never does.
package tracker

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// DeadlineWindow is how far ahead deadlines trigger a notification.
const DeadlineWindow = 48 * time.Hour

// ItemTime is the time of an entry on the clock of loc (zero when unreadable).
func ItemTime(it model.DeadlineItem, loc *time.Location) time.Time {
	at := model.ParseTime(it.At)
	switch {
	case at.IsZero():
		return at
	case it.Kind == "deadline":
		return model.DeadlineIn(at, loc)
	}
	return at.In(loc)
}

// Items builds the deadline/next-action entries for tracked jobs. Deadlines
// only matter while the application is still open (new/saved/preparing);
// next actions count for every job that is not hidden or rejected.
func Items(jobs []model.TrackedJob) []model.DeadlineItem {
	var out []model.DeadlineItem
	for _, j := range jobs {
		switch j.State {
		case model.StateNew, model.StateSaved, model.StatePreparing:
			if j.Deadline != "" && !j.Closed && !model.ParseTime(j.Deadline).IsZero() {
				out = append(out, model.DeadlineItem{JobID: j.ID, Title: j.Title, Company: j.Company, State: j.State, Kind: "deadline", Label: i18n.L("remind.deadline"), At: j.Deadline})
			}
		}
		if j.State == model.StateHidden || j.State == model.StateRejected {
			continue
		}
		if j.NextActionAt != "" && !model.ParseTime(j.NextActionAt).IsZero() {
			label := j.NextAction
			if label == "" {
				label = i18n.L("remind.nextStep")
			}
			out = append(out, model.DeadlineItem{JobID: j.ID, Title: j.Title, Company: j.Company, State: j.State, Kind: "action", Label: label, At: j.NextActionAt})
		}
	}
	return out
}

// Group buckets items by local calendar day relative to now and sorts each
// bucket by time. Overdue means an earlier day; an item earlier today stays in
// "today" so an interview at 14:00 does not read as overdue at 15:00.
func Group(items []model.DeadlineItem, now time.Time) model.DeadlineGroups {
	g := model.DeadlineGroups{Overdue: []model.DeadlineItem{}, Today: []model.DeadlineItem{}, Week: []model.DeadlineItem{}, Later: []model.DeadlineItem{}}
	today := contract.DayStart(now)
	for _, it := range items {
		at := ItemTime(it, now.Location())
		if at.IsZero() {
			continue
		}
		days := int(contract.DayStart(at).Sub(today).Round(24*time.Hour) / (24 * time.Hour))
		switch {
		case days < 0:
			g.Overdue = append(g.Overdue, it)
		case days == 0:
			g.Today = append(g.Today, it)
		case days <= 7:
			g.Week = append(g.Week, it)
		default:
			g.Later = append(g.Later, it)
		}
	}
	for _, b := range [][]model.DeadlineItem{g.Overdue, g.Today, g.Week, g.Later} {
		sort.SliceStable(b, func(i, j int) bool { return b[i].At < b[j].At })
	}
	return g
}

// WeekStart returns local Monday 00:00 of now's week.
func WeekStart(now time.Time) time.Time {
	d := contract.DayStart(now)
	back := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -back)
}

// Notice is one notification to show.
type Notice struct {
	Key   string
	Title string
	Body  string
	// JobID and Days (the milestone) are set on follow-up notices.
	JobID int64
	Days  int
}

// Due returns the notices due at now: deadlines within DeadlineWindow (not yet
// passed) and next actions falling on today's local date.
func Due(items []model.DeadlineItem, now time.Time) []Notice {
	var out []Notice
	today := contract.DayStart(now)
	for _, it := range items {
		at := ItemTime(it, now.Location())
		if at.IsZero() {
			continue
		}
		switch it.Kind {
		case "deadline":
			if at.After(now) && at.Sub(now) <= DeadlineWindow {
				out = append(out, Notice{
					Key:   fmt.Sprintf("deadline:%d:%s", it.JobID, it.At),
					Title: i18n.L("tracker.deadlineApproaching"),
					Body:  fmt.Sprintf("%s · %s (%s)", it.Company, it.Title, at.Format("2 Jan 15:04")),
				})
			}
		case "action":
			if contract.DayStart(at).Equal(today) {
				out = append(out, Notice{
					Key:   fmt.Sprintf("action:%d:%s", it.JobID, it.At),
					Title: i18n.L("tracker.todayLabel", it.Label),
					Body:  fmt.Sprintf("%s · %s (%s)", it.Company, it.Title, at.Format("15:04")),
				})
			}
		}
	}
	return out
}

// Store is the part of the database the Checker needs.
type Store interface {
	ListTracked(ctx context.Context) ([]model.TrackedJob, error)
	Notified(ctx context.Context, key string) (bool, error)
	MarkNotified(ctx context.Context, key string, at time.Time) error
}

// Checker sends each due notice at most once.
type Checker struct {
	Store Store
	// Send shows one notification; an error leaves the notice unmarked so the
	// next check retries it.
	Send func(Notice) error
	Now  func() time.Time
}

// Run sends the notices that are due and not yet sent; returns how many went out.
func (c *Checker) Run(ctx context.Context) (int, error) {
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	jobs, err := c.Store.ListTracked(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	notices := append(Due(Items(jobs), now), FollowUpNotices(jobs, now)...)
	for _, n := range notices {
		done, err := c.Store.Notified(ctx, n.Key)
		if err != nil {
			return sent, err
		}
		if done {
			continue
		}
		if err := c.Send(n); err != nil {
			return sent, err
		}
		if err := c.Store.MarkNotified(ctx, n.Key, now); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}
