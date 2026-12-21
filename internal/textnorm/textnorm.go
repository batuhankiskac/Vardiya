// Package textnorm holds the one text-folding rule used everywhere text is
// compared: canonical dedup keys, heuristics, and the full-text index. All of
// them must fold the same way, otherwise dedup and search disagree.
package textnorm

import (
	"regexp"
	"strings"
	"unicode"
)

var foldReplacer = strings.NewReplacer(
	"İ", "i", "I", "i", "ı", "i", "i̇", "i",
	"Ş", "s", "ş", "s", "Ç", "c", "ç", "c", "Ğ", "g", "ğ", "g",
	"Ö", "o", "ö", "o", "Ü", "u", "ü", "u",
	"Â", "a", "â", "a", "Î", "i", "î", "i", "Û", "u", "û", "u",
	"é", "e", "è", "e", "á", "a", "à", "a", "ä", "a", "ó", "o", "ñ", "n",
)

// Fold lower-cases s and maps Turkish (and a few common Latin) letters to
// ASCII, so "İSTANBUL", "İstanbul" and "istanbul" are equal, and so are
// "Mühendis" and "muhendis". Plain strings.ToLower is wrong for Turkish text:
// it turns "İ" into "i̇" (two runes) and leaves "ı" alone.
func Fold(s string) string {
	return strings.ToLower(foldReplacer.Replace(s))
}

// Key folds s and reduces it to space-separated alphanumeric words, for use
// in canonical keys: punctuation, dashes and repeated spaces disappear.
func Key(s string) string {
	f := Fold(s)
	var b strings.Builder
	space := false
	for _, r := range f {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return b.String()
}

var reNotRemote = regexp.MustCompile(`\b(?:no|not|non)[ -]remote\b|\bremote\s*:\s*no\b|\bnot (?:a )?remote\b|\bremote sensing\b|\buzaktan algilama\w*`)

// StripNotRemote removes phrases of folded text that contain a remote-work
// word but do not offer remote work ("no remote", "Remote Sensing").
func StripNotRemote(folded string) string { return reNotRemote.ReplaceAllString(folded, " ") }

// Collapse trims s and collapses every whitespace run into one space.
func Collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
