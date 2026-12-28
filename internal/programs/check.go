package programs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// CheckEvery is the minimum gap between two live checks of the same program:
// "at most daily", slightly under 24 h so an app that starts at the same time
// every morning still checks every day.
const CheckEvery = 20 * time.Hour

// Checker re-reads the pages of tracked programs and flips their status when
// applications open or close.
type Checker struct {
	Repo *Repo
	// Notified/MarkNotified are the tracker's de-duplication table.
	Notified     func(ctx context.Context, key string) (bool, error)
	MarkNotified func(ctx context.Context, key string, at time.Time) error
	// Fetch returns the page HTML (polite, robots-aware: webfetch.Fetcher).
	Fetch func(ctx context.Context, url string) (string, error)
	// Send shows a notification; nil disables notifications (status still updates).
	Send func(tracker.Notice) error
	Now  func() time.Time
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Run checks every tracked program that has not been checked within CheckEvery
// and returns how many pages were fetched. One failing page does not stop the
// others; its error is logged and the check is retried next run.
func (c *Checker) Run(ctx context.Context) (int, error) {
	items, err := c.Repo.TrackedPrograms(ctx)
	if err != nil {
		return 0, err
	}
	now := c.now()
	fetched := 0
	for _, it := range items {
		if ctx.Err() != nil {
			return fetched, ctx.Err()
		}
		if it.Program.URL == "" {
			continue
		}
		if t := model.ParseTime(it.Tracking.CheckedAt); !t.IsZero() && now.Sub(t).Abs() < CheckEvery {
			continue
		}
		if err := c.CheckOne(ctx, it); err != nil {
			slog.Warn("program check failed", "program", it.Program.Key, "err", err)
			continue
		}
		fetched++
	}
	return fetched, nil
}

// CheckOne fetches one program page and applies the result. It ignores the
// daily limit (used by "Şimdi kontrol et").
func (c *Checker) CheckOne(ctx context.Context, it Tracked) error {
	now := c.now()
	doc, err := c.Fetch(ctx, it.Program.URL)
	if err != nil {
		return err
	}
	det := DetectOpen(doc, it.Program.URL, now)
	status := it.Tracking.Status
	applyURL := it.Tracking.ApplyURL
	changed := false
	if det.Status != StatusUnknown {
		changed = det.Status != status ||
			det.Status == StatusOpen && !thisSeason(it.Program, it.Tracking, now) // the button is back a year later
		if t := it.Tracking; det.Status == StatusOpen && t.SeenAt != "" && t.SeenAt < t.CheckedAt && closedSince(it.Program, t, now) {
			changed = true // or after a closing day and at least one look without it
		}
		status = det.Status
		if det.ApplyURL != "" {
			applyURL = det.ApplyURL
		}
	}
	if err := c.Repo.RecordCheck(ctx, it.Program.ID, status, applyURL, changed, det.Status == StatusOpen, now); err != nil {
		return err
	}
	openedAt := now
	if !changed && status == StatusOpen && c.Notified != nil {
		// Try again when the notice of a recent opening could not be sent;
		// notifyOpen skips the ones that were.
		at := model.ParseTime(it.Tracking.ChangedAt)
		changed = !at.IsZero() && now.Sub(at) < liveNoticeFor
		openedAt = at.In(now.Location())
	}
	if changed && status == StatusOpen {
		return c.notifyOpen(ctx, it.Program, openedAt, now)
	}
	return nil
}

// notifyOpen sends "Başvurular açık" once per opening: the key embeds the day
// the opening was seen, so a second opening in the same calendar year is
// announced too (PG-15), while a repeated check of the same opening never
// notifies again. Both the fresh flip and the retries of a failed or held-back
// notice derive the day from the same stored changed_at, so they share one key
// (the tracker Checker's Notified/MarkNotified table provides the
// de-duplication).
func (c *Checker) notifyOpen(ctx context.Context, p Program, openedAt, now time.Time) error {
	if c.Send == nil {
		return nil
	}
	// The day in UTC: a trip to another time zone makes no new opening. It was the
	// local day once.
	key := fmt.Sprintf("program:live:%d:%s", p.ID, openedAt.UTC().Format(DateLayout))
	if c.Notified != nil {
		for _, k := range []string{key, fmt.Sprintf("program:live:%d:%s", p.ID, openedAt.In(now.Location()).Format(DateLayout))} {
			if done, err := c.Notified(ctx, k); err != nil || done {
				return err
			}
		}
	}
	if err := c.Send(tracker.Notice{Key: key, Title: i18n.L("programs.openTitle"), Body: i18n.L("programs.applicationsForAreOpen", p.Company, p.Name)}); err != nil {
		return err
	}
	if c.MarkNotified != nil {
		return c.MarkNotified(ctx, key, now)
	}
	return nil
}

// liveNoticeFor is how long after an opening was seen its notice is still sent.
const liveNoticeFor = 14 * 24 * time.Hour

// SendReminders sends the date-based reminders that are due and not yet sent,
// then the notices of seen openings that could not be shown at the time.
func (c *Checker) SendReminders(ctx context.Context) (int, error) {
	if c.Send == nil {
		return 0, nil
	}
	items, err := c.Repo.TrackedPrograms(ctx)
	if err != nil {
		return 0, err
	}
	now := c.now()
	sent := 0
	for _, n := range Reminders(items, now) {
		if c.Notified != nil {
			if done, err := c.Notified(ctx, n.Key); err != nil {
				return sent, err
			} else if done {
				continue
			}
		}
		if err := c.Send(n); err != nil {
			return sent, err
		}
		if c.MarkNotified != nil {
			if err := c.MarkNotified(ctx, n.Key, now); err != nil {
				return sent, err
			}
		}
		sent++
	}
	if c.Notified == nil {
		return sent, nil
	}
	for _, it := range items {
		at := model.ParseTime(it.Tracking.ChangedAt)
		if it.Tracking.Status != StatusOpen || at.IsZero() || now.Sub(at) >= liveNoticeFor {
			continue
		}
		if err := c.notifyOpen(ctx, it.Program, at.In(now.Location()), now); err != nil {
			return sent, err
		}
	}
	return sent, nil
}
