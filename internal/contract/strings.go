package contract

import "strings"

// FirstNonEmpty returns the first value that is not empty or whitespace-only,
// unchanged (the returned value is not trimmed).
func FirstNonEmpty(s ...string) string {
	for _, v := range s {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// FirstNonBlank returns the first value that is not the empty string. Unlike
// FirstNonEmpty it does not look at whitespace: callers whose input may
// legitimately be blank-but-present (URL query values, API fields) use this.
func FirstNonBlank(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// Clip cuts s to at most n runes.
func Clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
