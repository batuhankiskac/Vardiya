// Package contract holds the vocabulary shared by several domains: the closed
// value sets and the small helpers that must mean the same thing everywhere.
// It imports no other internal package, so every domain can depend on it
// without cycles; domain packages must not redefine these values themselves.
package contract

import (
	"strings"
	"unicode/utf8"
)

// SeniorityLevels is the closed seniority set, best to worst. Profile
// preferences, extraction, filters and the UI all use this one list.
var SeniorityLevels = []string{"intern", "junior", "mid", "senior", "lead", "manager", "director"}

// MaxJobBatch is the largest number of jobs one request may take into paid
// or scanned work: the services cap one "Ayrıştır"/"Eşleştir" request at it
// and the autopilot scans at most this many unscored jobs in one pass. It is
// one shared value because the caps must agree: a batch the UI accepts must
// be a batch every consumer can chew. The user-visible error texts name the
// same number.
const MaxJobBatch = 2000

// MinPostingText is the length in characters below which a posting text says
// too little to be extracted or scored. store.UnscoredIDs applies it in SQL.
const MinPostingText = 20

// HasPostingText reports whether text is long enough to be extracted or scored.
func HasPostingText(text string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(text)) >= MinPostingText
}
