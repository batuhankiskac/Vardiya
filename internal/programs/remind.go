package programs

import (
	"fmt"
	"slices"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// CloseWarnDays is how many days before a window closes the closing reminder
// fires.
const CloseWarnDays = 3

// Tracked is a program together with the user's tracking state.
type Tracked struct {
	Program  Program
	Tracking Tracking
}

// openedSince reports whether a live check saw this season open (an estimated
// date can be months off, so callers leave a wide margin). A page that
// only drops its button keeps the "open" status of the season before.
func openedSince(t Tracking, from time.Time) bool {
	if t.Status != StatusOpen {
		return false
	}
	at := model.ParseTime(t.ChangedAt)
	return at.IsZero() || !at.Before(from)
}

// SeenOpen reports whether a live check saw the season of p open that is on or next
// at now. The page may have opened well before the usual date.
func SeenOpen(p Program, t Tracking, now time.Time) bool {
	if !thisSeason(p, t, now) {
		return false
	}
	return !closedSince(p, t, now)
}

// closedSince reports a closing day of p that has passed since its page opened.
func closedSince(p Program, t Tracking, now time.Time) bool {
	at := model.ParseTime(t.ChangedAt)
	return !at.IsZero() && slices.ContainsFunc(p.Windows, func(w Window) bool {
		c := parseDate(w.Close, now.Location())
		return w.Confidence == Verified && !c.IsZero() && at.Before(c.AddDate(0, 0, 1)) && contract.DayStart(now).After(c)
	})
}

// thisSeason reports an opening that belongs to the season of p at now, or a page
// that offered to apply lately.
func thisSeason(p Program, t Tracking, now time.Time) bool {
	if seen := model.ParseTime(t.SeenAt); t.Status == StatusOpen && !seen.IsZero() && now.Sub(seen) < 30*24*time.Hour {
		return true
	}
	from := now.AddDate(0, -6, 0)
	if open := parseDate(NextWindow(p, now).Open, now.Location()); !open.IsZero() {
		if from = open.AddDate(0, -6, 0); from.After(now.AddDate(0, 0, -60)) {
			from = now.AddDate(0, 0, -60)
		}
	}
	return openedSince(t, from)
}

// Reminders returns the notices due at now for tracked programs:
//   - lead: from LeadDays before the window opens until it opens, or its page has; also for
//     the stated one that follows a window without a known last day;
//   - open: while the window runs (skipped once a live check saw it open,
//     because that sends its own, more certain, notice);
//   - close: during the last CloseWarnDays days of a running window.
//
// Keys embed the window date, so a corrected window notifies again while a
// repeated check of the same window never does (the tracker Checker's
// Notified/MarkNotified table provides the de-duplication).
func Reminders(items []Tracked, now time.Time) []tracker.Notice {
	var out []tracker.Notice
	today := contract.DayStart(now)
	for _, it := range items {
		if !it.Tracking.Tracked {
			continue
		}
		w := NextWindow(it.Program, now)
		label := it.Program.Company + " · " + it.Program.Name
		est := ""
		if w.Confidence != Verified {
			est = " " + i18n.L("programs.estimated")
		}
		open, cl := parseDate(w.Open, now.Location()), parseDate(w.Close, now.Location())
		coming, opens, seen := w, open, SeenOpen(it.Program, it.Tracking, now)
		if f := FollowingWindow(it.Program, w, now); f.Open != "" {
			coming, opens, seen = f, parseDate(f.Open, now.Location()), FollowingSeen(w, f, it.Tracking, now)
		}
		lead := it.Tracking.LeadDays
		if lead <= 0 {
			lead = DefaultLeadDays
		}
		if !opens.IsZero() && today.Before(opens) && !today.Before(opens.AddDate(0, 0, -lead)) && !seen {
			days := int(opens.Sub(today).Round(24*time.Hour) / (24 * time.Hour))
			out = append(out, tracker.Notice{
				Key:   fmt.Sprintf(model.NoticeProgramLeadPrefix+"%d:%s", it.Program.ID, coming.Open),
				Title: i18n.L("programs.leadTitle"),
				Body:  i18n.LN("programs.expectedToOpenInDays", days, label, days, est),
			})
		}
		state := w.StateAt(now)
		if state == StateOpen && !open.IsZero() && !openedSince(it.Tracking, open.AddDate(0, -6, 0)) {
			out = append(out, tracker.Notice{
				Key:   fmt.Sprintf(model.NoticeProgramOpenPrefix+"%d:%s", it.Program.ID, w.Open),
				Title: i18n.L("programs.openedTitle"),
				Body:  i18n.L("programs.theApplicationPeriodMayHave", label, est),
			})
		}
		// Unknown: only the deadline is expected, no opening date.
		if (state == StateOpen || state == StateUnknown) && !cl.IsZero() && !today.After(cl) && cl.Sub(today).Round(24*time.Hour) <= CloseWarnDays*24*time.Hour { // days of 25 hours
			days := int(cl.Sub(today).Round(24*time.Hour) / (24 * time.Hour))
			when := i18n.LN("programs.withinDays", days, days)
			if days == 0 {
				when = i18n.L("programs.today")
			}
			out = append(out, tracker.Notice{
				Key:   fmt.Sprintf("program:close:%d:%s", it.Program.ID, w.Close),
				Title: i18n.L("programs.closingTitle"),
				Body:  i18n.L("programs.applicationsClose", label, when, est),
			})
		}
	}
	return out
}
