package programs

import (
	"regexp"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// genericWords carry no program identity: every internship page has them.
var genericWords = map[string]bool{
	"program": true, "programi": true, "programme": true, "staj": true, "staji": true, "stajyer": true,
	"yaz": true, "uzun": true, "donem": true, "internship": true, "intern": true, "summer": true,
	"long": true, "term": true, "genc": true, "yetenek": true, "yetenekleri": true, "talent": true,
	"ve": true, "a": true, "the": true, "of": true, "and": true, "for": true,
	"yeni": true, "mezun": true, "ogrenci": true, "kariyer": true,
}

// companyStop are legal suffixes ignored when comparing company names.
var companyStop = map[string]bool{
	"as": true, "a": true, "s": true, "ltd": true, "sti": true, "inc": true, "holding": true,
	"turkiye": true, "turk": true, "teknoloji": true, "sanayii": true, "ticaret": true, "grubu": true, "group": true,
}

var year = regexp.MustCompile(`\b20\d\d\b`)

// yearless is the key of a name without the year of the season.
func yearless(s string) string {
	return strings.Join(strings.Fields(year.ReplaceAllString(textnorm.Key(s), " ")), " ")
}

func words(s string, stop map[string]bool) []string {
	var out []string
	for _, w := range strings.Fields(yearless(s)) {
		if !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

// SameCompany reports whether two company names denote the same company:
// the distinctive words of one are all contained in the other ("ASELSAN" vs
// "ASELSAN A.Ş.", "Garanti BBVA Teknoloji" vs "Garanti BBVA").
func SameCompany(a, b string) bool {
	wa, wb := words(a, companyStop), words(b, companyStop)
	if len(wa) == 0 || len(wb) == 0 {
		return false
	}
	return subset(wa, wb) || subset(wb, wa)
}

func subset(small, big []string) bool {
	set := map[string]bool{}
	for _, w := range big {
		set[w] = true
	}
	for _, w := range small {
		if !set[w] {
			return false
		}
	}
	return true
}

// Similarity scores how likely a job is the posting of program p, 0..1. The
// company must match; the title then adds evidence through the distinctive
// words of the program name ("Step Up", "SKY Discover") with a smaller credit
// for the generic internship words.
func Similarity(p Program, company, title string) float64 {
	if !SameCompany(p.Company, company) {
		return 0
	}
	if a, b := yearless(p.Name), yearless(title); a != "" && (a == b || (strings.Contains(b, a) || strings.Contains(a, b)) && len(words(shorter(a, b), genericWords)) > 0) {
		return 0.95 // the posting carries the program's own name
	}
	pn := words(p.Name, genericWords)
	jt := words(title, genericWords)
	score := 0.3
	if len(pn) > 0 && len(jt) > 0 {
		inter := 0
		set := map[string]bool{}
		for _, w := range jt {
			set[w] = true
		}
		for _, w := range pn {
			if set[w] {
				inter++
			}
		}
		union := len(pn) + len(jt) - inter
		score += 0.7 * float64(inter) / float64(union)
	}
	if kindMatches(p.Type, title) {
		score += 0.15
	}
	if score > 1 {
		score = 1
	}
	return score
}

// LinkThreshold is the minimum Similarity for a job to show a program badge.
const LinkThreshold = 0.5

func kindMatches(t Type, title string) bool {
	f := textnorm.Fold(title)
	switch t {
	case TypeSummer:
		return strings.Contains(" "+textnorm.Key(title)+" ", " yaz ") || strings.Contains(f, "summer")
	case TypeLong, TypeTerm:
		return strings.Contains(f, "uzun") || strings.Contains(f, "long") || strings.Contains(f, "donem")
	case TypeMT:
		return strings.Contains(f, "management trainee") || strings.Contains(f, "yonetici adayi")
	case TypeNewGrad:
		return strings.Contains(f, "mezun") || strings.Contains(f, "graduate")
	}
	return false
}

// BestMatch returns the best-scoring program for a job at or above
// LinkThreshold, if any.
func BestMatch(ps []Program, company, title string) (Program, float64, bool) {
	var best Program
	bs := 0.0
	for _, p := range ps {
		if s := Similarity(p, company, title); s > bs {
			best, bs = p, s
		}
	}
	return best, bs, bs >= LinkThreshold
}

func shorter(a, b string) string {
	if len(a) <= len(b) {
		return a
	}
	return b
}
