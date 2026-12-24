package sources

import (
	"regexp"
	"strings"
)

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
