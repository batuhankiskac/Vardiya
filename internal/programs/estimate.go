package programs

import (
	"sort"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Resolve returns the application window of p for year, in order of trust:
//  1. a stored window of that year (keeps its own confidence);
//  2. the most recent earlier window shifted into year (estimated);
//  3. the program's typical month range (estimated);
//  4. the zero Window (nothing known).
//
// Shifting keeps month and day and the span between open and close, so a
// window that wraps over New Year stays wrapped.
func Resolve(p Program, year int, loc *time.Location) Window {
	if loc == nil {
		loc = time.Local
	}
	for _, w := range p.Windows {
		if w.Year == year && (w.Open != "" || w.Close != "") {
			return w
		}
	}
	prev := append([]Window(nil), p.Windows...)
	sort.Slice(prev, func(i, j int) bool { return prev[i].Year > prev[j].Year })
	for _, w := range prev {
		if w.Year >= year || (w.Open == "" && w.Close == "") {
			continue
		}
		delta := year - w.Year
		return Window{Year: year, Open: shift(w.Open, delta, loc), Close: shift(w.Close, delta, loc), Confidence: Estimated, Source: i18n.L("programs.source.lastYear")}
	}
	if p.StartMonth >= 1 && p.StartMonth <= 12 {
		end := p.EndMonth
		if end < 1 || end > 12 {
			end = p.StartMonth
		}
		closeYear := year
		if end < p.StartMonth {
			closeYear++
		}
		open := time.Date(year, time.Month(p.StartMonth), 1, 0, 0, 0, 0, loc)
		// Day 0 of the next month is the last day of end month.
		cl := time.Date(closeYear, time.Month(end)+1, 0, 0, 0, 0, 0, loc)
		return Window{Year: year, Open: open.Format(DateLayout), Close: cl.Format(DateLayout), Confidence: Estimated, Source: i18n.L("programs.source.typical")}
	}
	return Window{}
}

// shift moves a date string delta years forward; "" stays "".
func shift(s string, delta int, loc *time.Location) string {
	t := parseDate(s, loc)
	if t.IsZero() {
		return ""
	}
	return time.Date(t.Year()+delta, t.Month(), t.Day(), 0, 0, 0, 0, loc).Format(DateLayout)
}

// ends reports the last day the window is relevant (close, else open).
func (w Window) end(loc *time.Location) time.Time {
	if t := parseDate(w.Close, loc); !t.IsZero() {
		return t
	}
	return parseDate(w.Open, loc)
}

// NextWindow returns the window that is current or next relative to now: this
// year's unless it already closed, then next year's. A window with only an
// open date has no known end, so it stays until the next one is near. The zero Window means
// nothing is known. A date somebody stated comes before an estimate.
func NextWindow(p Program, now time.Time) Window {
	loc := now.Location()
	today := contract.DayStart(now)
	w := Resolve(p, now.Year(), loc)
	if c := parseDate(w.Close, loc); w.Open == "" && w.Close == "" || !c.IsZero() && c.Before(today) {
		w = Resolve(p, now.Year()+1, loc)
	} else if next := Resolve(p, now.Year()+1, loc); w.Confidence != Verified && next.Confidence == Verified {
		w = next // "opens in October" as a rule, but this time in January
	} else if o := parseDate(w.Open, loc); w.Close == "" && today.Sub(o) > 180*24*time.Hour {
		// Opened long ago and the next one is near: that is the one to wait for.
		if no := parseDate(next.Open, loc); !no.IsZero() && no.Sub(today) <= 90*24*time.Hour {
			w = next
		}
	}
	// A window that wrapped from last year may still be running.
	if w.Open == "" && w.Close == "" {
		return w
	}
	if lastYear := Resolve(p, now.Year()-1, loc); lastYear.Close != "" && (lastYear.Confidence == Verified || w.Confidence != Verified) {
		if e := lastYear.end(loc); !e.Before(today) {
			if o := parseDate(lastYear.Open, loc); !o.After(today) {
				return lastYear
			}
		}
	}
	// One that opened before New Year and has no known last day goes on, as within a year,
	// unless this year's has opened. One with nothing but a last day counts as opened.
	this := Resolve(p, now.Year(), loc)
	begun := this.Confidence == Verified && (this.Open != "" || this.Close != "") && !parseDate(this.Open, loc).After(today)
	if last := Resolve(p, now.Year()-1, loc); !begun && last.Close == "" && last.Confidence == Verified {
		if o := parseDate(last.Open, loc); !o.IsZero() && !o.After(today) && today.Sub(o) <= 180*24*time.Hour {
			return last
		}
	}
	return w
}

// FollowingWindow returns the stated window to come while w, the one NextWindow chose, goes on
// without a known last day. The zero Window means there is none.
func FollowingWindow(p Program, w Window, now time.Time) Window {
	loc := now.Location()
	if w.Close != "" || w.StateAt(now) != StateOpen {
		return Window{}
	}
	for year := now.Year(); year <= now.Year()+1; year++ {
		if n := Resolve(p, year, loc); n.Confidence == Verified && parseDate(n.Open, loc).After(contract.DayStart(now)) {
			return n
		}
	}
	return Window{}
}

// FollowingSeen reports whether a live check saw the season of f, the FollowingWindow of w,
// open early: in the last 30 days before it. ChangedAt may be the first look at a page open
// since w began, so an earlier one says nothing; a reminder too many beats one too few.
func FollowingSeen(w, f Window, t Tracking, now time.Time) bool {
	from := parseDate(f.Open, now.Location()).AddDate(0, 0, -30)
	if o := parseDate(w.Open, now.Location()).AddDate(0, 0, 14); o.After(from) {
		from = o
	}
	return openedSince(t, from)
}

// State places today relative to a window.
type State string

const (
	StateUnknown  State = "unknown"
	StateUpcoming State = "upcoming"
	StateOpen     State = "open"
	StateClosed   State = "closed"
)

// StateAt reports where today falls relative to w. A window with only an open
// date is "open" from that day on until it is replaced by a later year's.
func (w Window) StateAt(now time.Time) State {
	loc := now.Location()
	today := contract.DayStart(now)
	o, c := parseDate(w.Open, loc), parseDate(w.Close, loc)
	switch {
	case o.IsZero() && c.IsZero():
		return StateUnknown
	case o.IsZero() && w.Confidence == Estimated && !today.After(c):
		return StateUnknown // last year's deadline moved on: nothing says it has opened
	case !o.IsZero() && today.Before(o):
		return StateUpcoming
	case !c.IsZero() && today.After(c):
		return StateClosed
	default:
		return StateOpen
	}
}
