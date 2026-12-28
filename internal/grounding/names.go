package grounding

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// AmbiguousNames (folded) need an upper-case first letter to count.
var AmbiguousNames = map[string]bool{"go": true, "c": true, "r": true, "rust": true, "ruby": true, "swift": true, "dart": true, "spark": true,
	"express": true, "spring": true, "unity": true, "oracle": true, "zig": true, "gin": true, "helm": true, "sentry": true, "assembly": true, "node": true, "elastic": true,
	// professional pack: also ordinary words
	"word": true, "logo": true, "mikro": true, "lean": true, "outlook": true, "canva": true}

// EverydayNames (folded) are ordinary words when a text writes them in lower
// case ("the rest of the team"); a source may still name the tool that way.
var EverydayNames = map[string]bool{"rest": true, "react": true, "excel": true, "flask": true, "jest": true, "rails": true, "bootstrap": true,
	"electron": true, "illustrator": true}

// letterLevel follows the letter of "C level" and "C seviyesi".
var letterLevel = regexp.MustCompile(`^[ -](level|suite|seviye|sinif)`)

// EverydayUse reports that an ambiguous name at sp is not the technology: it is
// written in lower case, or it is a letter of "R&D", "R & D", "D&R" or "C-level".
func EverydayUse(orig, folded string, sp [2]int) bool {
	if !Capitalised(orig, folded, sp[0]) {
		return true
	}
	rs := []rune(folded)
	after := string(rs[sp[1]:min(len(rs), sp[1]+5)])
	if sp[1]-sp[0] == 1 && letterLevel.MatchString(string(rs[sp[1]:min(len(rs), sp[1]+8)])) {
		return true
	}
	if sp[1]-sp[0] > 1 { // "Word&Excel" is a list
		return false
	}
	return strings.HasPrefix(after, "&") || sp[0] > 0 && rs[sp[0]-1] == '&' ||
		strings.HasPrefix(after, " & d") && (len(after) == 4 || !unicode.IsLetter([]rune(after)[4]))
}

// Capitalised tells whether the rune at position pos of the folded
// text starts an upper-case word in the original text. Folding changes
// the number of runes for "ß" and the like: then each rune is folded to find the place.
func Capitalised(orig, folded string, pos int) bool {
	o := []rune(orig)
	if len(o) != utf8.RuneCountInString(folded) {
		o = []rune(norm.NFC.String(orig))
		at := 0
		for i, r := range o {
			if at >= pos {
				return at == pos && unicode.IsUpper(o[i])
			}
			if at++; r > unicode.MaxASCII {
				at += utf8.RuneCountInString(textnorm.Fold(string(r))) - 1
			}
		}
		return false
	}
	if pos >= len(o) {
		return false
	}
	return unicode.IsUpper(o[pos])
}

// TermSpans returns rune spans of whole-word occurrences of term in hay.
func TermSpans(hay, term string) [][2]int {
	h, t := []rune(hay), []rune(term)
	var out [][2]int
	for i := 0; i+len(t) <= len(h); i++ {
		if h[i] != t[0] || string(h[i:i+len(t)]) != term {
			continue
		}
		if i > 0 && (unicode.IsLetter(h[i-1]) || unicode.IsDigit(h[i-1])) {
			continue
		}
		e := i + len(t)
		if e < len(h) {
			n := h[e]
			last := t[len(t)-1]
			if last == '+' || last == '#' {
				// "C++98": digits and letters after a symbol suffix are fine,
				// another "+" ("C+++") is not.
				if n == '+' || n == '#' {
					continue
				}
			} else {
				if unicode.IsLetter(n) || unicode.IsDigit(n) || n == '+' || n == '#' {
					continue
				}
			}
		}
		out = append(out, [2]int{i, e})
		i = e - 1
	}
	return out
}
