package tracker

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// CalendarEvent is one calendar entry to serialize. AllDay events use Start's
// calendar date (UTC) as a DATE value; timed events are UTC timestamps.
type CalendarEvent struct {
	UID         string
	Start       time.Time
	AllDay      bool
	Summary     string
	Description string
}

// EventsFromJobs builds calendar events for tracked deadlines and next
// actions. Deadline entries follow the same open-state rule as Items; next
// actions count for every job that is not hidden or rejected. A deadline at
// model.EndOfDay is a date without a time, and so is midnight on the user's
// clock (the time the date pickers start with).
func EventsFromJobs(jobs []model.TrackedJob) []CalendarEvent {
	items := Items(jobs)
	out := make([]CalendarEvent, 0, len(items))
	for _, it := range items {
		at := model.ParseTime(it.At)
		if at.IsZero() {
			continue
		}
		at = at.UTC()
		day, allDay := at, it.Kind == "deadline" && model.IsEndOfDay(at)
		if local := at.In(time.Local); !allDay && local.Equal(contract.DayStart(local)) {
			day, allDay = local, true
		}
		if allDay {
			at = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		}
		label := jobLabel(it.Company, it.Title)
		var summary, desc string
		switch it.Kind {
		case "deadline":
			summary = i18n.L("tracker.ics.deadline", label)
			desc = i18n.L("tracker.ics.deadlineDesc", label)
		default:
			lbl := strings.TrimSpace(it.Label)
			if lbl == "" || lbl == i18n.T(i18n.TR, "remind.nextStep") || lbl == i18n.T(i18n.EN, "remind.nextStep") {
				summary = i18n.L("tracker.ics.next", label)
				desc = label
			} else {
				summary = i18n.L("tracker.ics.nextLabel", lbl, label)
				desc = i18n.L("tracker.ics.nextLabelDesc", lbl, label)
			}
		}
		out = append(out, CalendarEvent{
			UID:         fmt.Sprintf("vardiya-job-%d-%s@vardiya", it.JobID, it.Kind),
			Start:       at,
			AllDay:      allDay,
			Summary:     summary,
			Description: desc,
		})
	}
	return out
}

func jobLabel(company, title string) string {
	switch {
	case company != "" && title != "":
		return company + " — " + title
	case company != "":
		return company
	default:
		return title
	}
}

// BuildICS renders events as an RFC 5545 VCALENDAR: CRLF line endings, UTC
// DTSTAMP, stable caller-provided UIDs, TEXT escaping and 75-octet line
// folding that never splits a UTF-8 rune. Empty input yields a valid empty
// calendar (no VEVENT).
func BuildICS(events []CalendarEvent, now time.Time) string {
	if now.IsZero() {
		now = time.Now()
	}
	stamp := now.UTC().Format("20060102T150405Z")
	var lines []string
	add := func(s string) { lines = append(lines, foldLine(s)) }
	add("BEGIN:VCALENDAR")
	add("VERSION:2.0")
	add("PRODID:-//Vardiya//Vardiya Takip//TR")
	add("CALSCALE:GREGORIAN")
	add("METHOD:PUBLISH")
	add("X-WR-CALNAME:Vardiya")
	for i, ev := range events {
		if ev.Start.IsZero() {
			continue
		}
		uid := ev.UID
		if uid == "" {
			uid = fmt.Sprintf("vardiya-event-%d@vardiya", i+1)
		}
		start := ev.Start.UTC()
		add("BEGIN:VEVENT")
		add("UID:" + escapeText(uid))
		add("DTSTAMP:" + stamp)
		if ev.AllDay {
			add("DTSTART;VALUE=DATE:" + start.Format("20060102"))
			add("DTEND;VALUE=DATE:" + start.AddDate(0, 0, 1).Format("20060102"))
		} else {
			add("DTSTART:" + start.Format("20060102T150405Z"))
			add("DTEND:" + start.Add(time.Hour).Format("20060102T150405Z"))
		}
		add("SUMMARY:" + escapeText(ev.Summary))
		if ev.Description != "" {
			add("DESCRIPTION:" + escapeText(ev.Description))
		}
		add("END:VEVENT")
	}
	add("END:VCALENDAR")
	return strings.Join(lines, "\r\n") + "\r\n"
}

// escapeText applies RFC 5545 TEXT escaping: backslash, semicolon, comma and
// newlines.
func escapeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

// foldLine folds one content line at 75 octets (first line 75, continuation
// lines 74 plus the leading space) without splitting a UTF-8 rune.
func foldLine(line string) string {
	if len(line) <= 75 {
		return line
	}
	var b strings.Builder
	rest := line
	first := true
	for len(rest) > 0 {
		limit := 75
		if !first {
			b.WriteString("\r\n ")
			limit = 74
		}
		if len(rest) <= limit {
			b.WriteString(rest)
			break
		}
		cut := limit
		for cut > 0 && !utf8.RuneStart(rest[cut]) {
			cut--
		}
		if cut == 0 {
			cut = limit
		}
		b.WriteString(rest[:cut])
		rest = rest[cut:]
		first = false
	}
	return b.String()
}
