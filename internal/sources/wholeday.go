package sources

import (
	"regexp"
	"strings"
)

// reWholeDay recognizes a whole-day deadline in the timestamp shapes boards
// write: a bare date, or midnight with an optional zone ("Z", " UTC", a
// spaced offset as Ruby prints it). It deliberately does not treat 23:59 as
// whole-day; webfetch.reWholeDay does for JSON-LD, whose shapes differ, so
// the two recognizers stay per-domain rather than merged into one pattern.
// What a whole-day deadline MEANS is one rule, in model: model.IsDateOnly
// detects it and model.EndOfDay stores it as the end of that day.
var reWholeDay = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})([T ]00:00(:00(\.0+)?)?(Z| ?UTC| ?[+-]\d{2}:?\d{2})?)?$`)

// wholeDay cuts a deadline at midnight to its date: the day meant is the named
// one, to its end, not the moment it begins.
func wholeDay(s string) string {
	if m := reWholeDay.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1]
	}
	return s
}

func kkDeadline(s string) string {
	if d := wholeDay(s); len(d) == 10 {
		return timeFrom(d)
	}
	return kkTime(s)
}
