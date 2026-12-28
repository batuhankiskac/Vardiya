// Package textnorm holds the one text-folding rule used everywhere text is
// compared: canonical dedup keys, heuristics, and the full-text index. All of
// them must fold the same way, otherwise dedup and search disagree.
package textnorm

import (
	"html"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var foldReplacer = strings.NewReplacer(
	"İ", "i", "I", "i", "ı", "i", "i̇", "i",
	"Ş", "s", "ş", "s", "Ç", "c", "ç", "c", "Ğ", "g", "ğ", "g",
	"Ö", "o", "ö", "o", "Ü", "u", "ü", "u",
	"Â", "a", "â", "a", "Î", "i", "î", "i", "Û", "u", "û", "u",
	"é", "e", "è", "e", "á", "a", "à", "a", "ä", "a", "ó", "o", "ñ", "n",
	"É", "e", "È", "e", "Á", "a", "À", "a", "Ä", "a", "Ó", "o", "Ñ", "n",
	"ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi", "ﬄ", "ffl", "ß", "ss", "ẞ", "ss",
)

// Fold lower-cases s and maps Turkish (and a few common Latin) letters to
// ASCII, so "İSTANBUL", "İstanbul" and "istanbul" are equal, and so are
// "Mühendis" and "muhendis". Plain strings.ToLower is wrong for Turkish text:
// it turns "İ" into "i̇" (two runes) and leaves "ı" alone.
func Fold(s string) string {
	// Combining marks (U+0300 to U+036F) start with these bytes: "u" + "̈" is "ü".
	if strings.IndexByte(s, 0xCC) >= 0 || strings.IndexByte(s, 0xCD) >= 0 {
		s = norm.NFC.String(s)
	}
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

// SignedKey is Key that keeps a "+" or "#" run closing a word; in
// "R+D" the sign separates two words. "C", "C++" and "C#" stay apart.
func SignedKey(s string) string {
	rs := []rune(Fold(s))
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	sign := func(r rune) bool { return r == '+' || r == '#' }
	var b strings.Builder
	space := false
	for i := 0; i < len(rs); i++ {
		switch {
		case word(rs[i]):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(rs[i])
		case sign(rs[i]) && i > 0 && word(rs[i-1]):
			end := i
			for end < len(rs) && sign(rs[end]) {
				end++
			}
			if end == len(rs) || !word(rs[end]) {
				b.WriteString(string(rs[i:end]))
			}
			space = true
			i = end - 1
		default:
			space = true
		}
	}
	return b.String()
}

var reNotRemote = regexp.MustCompile(`\b(?:no|not|non)[ -]remote\b|\bremote\s*:\s*no\b|\bnot (?:a )?remote\b|\bremote (?:is |work )?not (?:possible|available|an option)\b|\buzaktan (?:calisma\w* )?(?:(?:imkan\w*|mumkun|uygun|secene\w*) )?(?:degil\w*|yok\w*)|\bremote sensing\b|\buzaktan algilama\w*`)

// StripNotRemote removes phrases of folded text that contain a remote-work
// word but do not offer remote work ("no remote", "Remote Sensing").
func StripNotRemote(folded string) string { return reNotRemote.ReplaceAllString(folded, " ") }

// Collapse trims s and collapses every whitespace run into one space.
func Collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

var reEntity = regexp.MustCompile(`&(#\d+|#[xX][0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]*);`)

// Plain cleans a one-line field. Some boards send it as HTML ("R&amp;D"); an
// "&" without the closing ";" is text ("P&LT").
func Plain(s string) string {
	return Collapse(reEntity.ReplaceAllStringFunc(s, html.UnescapeString))
}
