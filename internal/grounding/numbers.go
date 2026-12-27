// Package grounding holds the claim-grounding helpers shared by the apply
// validator and the interview coach: how numbers are read out of a text and
// what a person may state about time and pay without citing a fact. It is a
// neutral package: it depends only on profile and textnorm, so neither apply
// nor interview needs to import the other.
package grounding

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Number is one quantity read out of a text: raw as written, norm normalised
// ("1,5 milyon" -> raw "1,5 milyon", norm "1500000"; "40%" keeps its sign).
type Number struct {
	Raw  string
	Norm string
}

// numberWords are the folded number words. Those in weakNumbers are also
// everyday words ("yedi" is "ate", "on" is English, "uç" folds like "üç"):
// alone they are never a claim.
var (
	numberWords = map[string]int{
		"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12,
		"thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
		"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
		"hundred": 100, "thousand": 1e3, "million": 1e6,
		"bir": 1, "iki": 2, "uc": 3, "dort": 4, "bes": 5, "alti": 6, "yedi": 7, "sekiz": 8, "dokuz": 9, "on": 10,
		"yirmi": 20, "otuz": 30, "kirk": 40, "elli": 50, "altmis": 60, "yetmis": 70, "seksen": 80, "doksan": 90,
		"yuz": 100, "bin": 1e3, "milyon": 1e6,
	}
	weakNumbers    = map[string]bool{"one": true, "bir": true, "uc": true, "alti": true, "yedi": true, "on": true, "yuz": true, "bin": true}
	englishNumbers = map[string]bool{"one": true, "two": true, "three": true, "four": true, "five": true, "six": true, "seven": true, "eight": true,
		"nine": true, "ten": true, "eleven": true, "twelve": true, "thirteen": true, "fourteen": true, "fifteen": true, "sixteen": true, "seventeen": true, "eighteen": true, "nineteen": true, "twenty": true, "thirty": true, "forty": true, "fifty": true, "sixty": true,
		"seventy": true, "eighty": true, "ninety": true, "hundred": true, "thousand": true, "million": true}
	turkishUnit = map[string]bool{"bir": true, "iki": true, "uc": true, "dort": true, "bes": true, "alti": true, "yedi": true, "sekiz": true, "dokuz": true, "bin": true}
)

// wordNumbers reads number words, compounds included ("yirmi beş",
// "twenty-five", "iki yüz"). weak holds single words that may not be numbers.
func wordNumbers(s string) (claims, weak []Number) {
	type part struct {
		raw, fold string // raw is empty in the rest of a joined word
		sure      bool   // a weak word that is a number here
	}
	var ws []part
	toks := Tokenize(s)
	for k, w := range toks {
		f := textnorm.Fold(w.Text)
		// "Yüzden fazla", "bini aşkın", but not "bu yüzden fazla mesai".
		if m := reWeakEnding.FindStringSubmatch(f); m != nil && k+1 < len(toks) && overWords[textnorm.Fold(toks[k+1].Text)] &&
			(k == 0 || !slices.Contains([]string{"bu", "o", "su"}, textnorm.Fold(toks[k-1].Text))) {
			ws = append(ws, part{w.Text, m[1], true})
			continue
		}
		for i, p := range turkishNumber(f) {
			if i == 0 {
				ws = append(ws, part{w.Text, p, false})
			} else {
				ws = append(ws, part{"", p, false})
			}
		}
	}
	fold := func(i int) string {
		if i >= 0 && i < len(ws) {
			return ws[i].fold
		}
		return ""
	}
	for i := 0; i < len(ws); {
		total, cur, last, j := 0, 0, 0, i // last: size of the word before, 0 at the start
		for ; j < len(ws); j++ {
			w := fold(j)
			v := numberWords[w]
			prev := fold(j - 1)
			if next := fold(j + 1); w == "and" && last >= 100 && englishNumbers[prev] && englishNumbers[next] && numberWords[next] < 100 && numberWords[fold(j+2)] < 100 {
				j++ // "one hundred and twenty"
				w, v = next, numberWords[next]
			}
			ok := v > 0
			switch {
			case !ok:
			case j > i && englishNumbers[w] != englishNumbers[prev]: // "one hundred on-site"
				ok = false
			case w == "one" && j > i && fold(j+1) == "on": // "twenty one-on-one"
				ok = false
			case w == "on" && !turkishUnit[fold(j+1)] && j > i && last < 100:
				ok = false
			case v < 10:
				ok = last == 0 || last >= 100 || last >= 20 && last < 100 || last == 10 && fold(j-1) == "on" && turkishUnit[w]
			case v < 100:
				ok = last == 0 || last >= 100
			case v == 100:
				ok = (last < 20 && last != 10 || last >= 1000) && !(w == "yuz" && strings.HasPrefix(fold(j+1), "yuz")) // "yüz yüze"
			default:
				ok = last == 0 || last < 1000
			}
			if !ok {
				break
			}
			switch {
			case v < 100:
				cur += v
			case v == 100:
				cur = max(cur, 1) * 100
			default:
				total, cur = total+max(cur, 1)*v, 0
			}
			last = v
		}
		if j == i {
			i++
			continue
		}
		var raw []string
		for k := i; k < j; k++ {
			if ws[k].raw != "" {
				raw = append(raw, ws[k].raw)
			}
		}
		n := Number{Raw: strings.Join(raw, " "), Norm: strconv.Itoa(total + cur)}
		percent := i > 0 && fold(i-1) == "yuzde" || fold(j) == "percent" || fold(j) == "per" && fold(j+1) == "cent"
		if percent {
			n.Norm += "%"
		}
		// "on bin locations" is English unless the text shows otherwise.
		onBin := j == i+2 && fold(i) == "on" && fold(i+1) == "bin" && !strings.ContainsAny(s, turkishLetters)
		if !percent && !ws[i].sure && (onBin || j == i+1 && weakNumbers[fold(i)]) {
			weak = append(weak, n)
		} else {
			claims = append(claims, n)
		}
		i = j
	}
	return claims, weak
}

// The endings a Turkish number word takes ("yirmiden fazla", "ellinin
// üzerinde"). The weak words stay as they are ("yüzden" is "because of"), and
// so do the words that only look like a number with an ending.
var (
	reNumberEnding = regexp.MustCompile(`^(iki|dor[td]|bes|sekiz|dokuz|yirmi|otuz|kirk|elli|altmis|yetmis|seksen|doksan|milyon)(?:[dt][ae]n?|y?[aeiu]|n?[iu]n|s?[ae]r|l[iu]k)$`)
	notNumbers     = map[string]bool{"besi": true, "besin": true, "beste": true, "beser": true, "binbir": true}
	turkishNumbers = []string{"bir", "iki", "uc", "dort", "bes", "alti", "yedi", "sekiz", "dokuz", "on", "yirmi", "otuz", "kirk", "elli", "altmis",
		"yetmis", "seksen", "doksan", "yuz", "bin", "milyon"}
)

// turkishNumber returns the number words in one folded word: "yirmibes" is
// "yirmi", "bes", "yirmiden" is "yirmi". Any other word is returned as it is.
func turkishNumber(w string) []string {
	if numberWords[w] > 0 || notNumbers[w] {
		return []string{w}
	}
	if m := reNumberEnding.FindStringSubmatch(w); m != nil {
		return []string{strings.Replace(m[1], "dord", "dort", 1)}
	}
	var split func(rest string, last int) []string
	split = func(rest string, last int) []string {
		for _, n := range turkishNumbers {
			v := numberWords[n]
			if !strings.HasPrefix(rest, n) || last > 0 && !(v >= 100 && v != last || last >= 100 || last >= 10 && v < 10) {
				continue
			}
			if rest == n {
				return []string{n}
			}
			if more := split(rest[len(n):], v); more != nil {
				return append([]string{n}, more...)
			}
		}
		if m := reNumberEnding.FindStringSubmatch(rest); m != nil && last >= 10 {
			return []string{strings.Replace(m[1], "dord", "dort", 1)}
		}
		return nil
	}
	if parts := split(w, 0); len(parts) > 1 {
		return parts
	}
	return []string{w}
}

var (
	reWeakEnding = regexp.MustCompile(`^(uc|alti|yedi|on|yuz|bin)(?:[dt][ae]n|y?[iu])$`)
	overWords    = map[string]bool{"fazla": true, "cok": true, "askin": true, "az": true}
)

const turkishLetters = "çğışöüİÇĞŞÖÜ"

// GroundNumbers are the numbers a text supports.
func GroundNumbers(s string) map[string]bool {
	out := map[string]bool{}
	for _, n := range NumbersIn(s) {
		out[n.Norm] = true
	}
	for _, m := range reGluedUnit.FindAllStringSubmatch(s, -1) { // "200ms"
		for _, n := range NumbersIn(m[2] + " " + m[3]) {
			out[n.Norm] = true
		}
	}
	addOrdinals(out, s)
	_, rest := digitNumbers(s)
	for _, line := range strings.Split(rest, "\n") {
		_, weak := wordNumbers(line)
		for _, n := range weak {
			switch strings.ToLowerSpecial(unicode.TurkishCase, n.Raw) {
			case "one", "bir", "on bin", "üç", "altı", "yedi", "yüz", "bin":
				out[n.Norm] = true
			case "on": // not the English preposition
				if strings.ContainsAny(line, turkishLetters) {
					out[n.Norm] = true
				}
			}
		}
	}
	return out
}

// ordinals are read on the supporting side only, and only of a school class or a
// year of study: "sekizinci sınıf" supports "8. sınıf", while "third-party" is no 3.
var ordinals = map[string]int{
	"birinci": 1, "ikinci": 2, "ucuncu": 3, "dorduncu": 4, "besinci": 5, "altinci": 6, "yedinci": 7, "sekizinci": 8, "dokuzuncu": 9, "onuncu": 10,
	"onbirinci": 11, "onikinci": 12,
	"first": 1, "second": 2, "third": 3, "fourth": 4, "fifth": 5, "sixth": 6, "seventh": 7, "eighth": 8, "ninth": 9, "tenth": 10, "eleventh": 11, "twelfth": 12,
}

var reSchoolClass = regexp.MustCompile(`^(sinif|grade|years?$|yil)`)

// ofSchoolClass: a class follows, also behind more ordinals ("sixth and seventh grade").
func ofSchoolClass(toks []Word) bool {
	for _, t := range toks {
		f := textnorm.Fold(t.Text)
		if reSchoolClass.MatchString(f) {
			return true
		}
		switch f {
		case "and", "or", "to", "ve", "veya", "ile", "on":
			continue
		}
		if ordinals[f] == 0 {
			return false
		}
	}
	return false
}

func addOrdinals(out map[string]bool, s string) {
	prev := ""
	toks := Tokenize(s)
	for i, w := range toks {
		f := textnorm.Fold(w.Text)
		if n := ordinals[f]; n > 0 && ofSchoolClass(toks[i+1:]) {
			if prev == "on" && n < 10 && (strings.HasSuffix(f, "nci") || strings.HasSuffix(f, "ncu")) { // "on ikinci"
				n += 10
			}
			out[strconv.Itoa(n)] = true
		}
		prev = f
	}
}

// Numbers returns the numbers in s without their percent sign. words also
// counts number words and the days and months of dates, for a text that other
// claims rest on. A number written together with its unit ("25kg", "50.000TL")
// counts here, "3D" does not.
func Numbers(s string, words bool) map[string]bool {
	out := map[string]bool{}
	if words {
		for _, re := range []*regexp.Regexp{monthYear, numericDate} {
			for _, d := range re.FindAllString(s, -1) {
				for _, n := range reDigits.FindAllString(d, -1) {
					out[strings.TrimLeft(n, "0")] = true
				}
			}
		}
	}
	if words {
		s = reGluedUnit.ReplaceAllString(s, "$1$2 $3")
		for n := range GroundNumbers(s) {
			out[strings.TrimSuffix(n, "%")] = true
		}
		return out
	}
	digits, _ := digitNumbers(reGluedUnit.ReplaceAllStringFunc(s, func(m string) string {
		if g := reGluedUnit.FindStringSubmatch(m); !reNameSuffix.MatchString(g[3]) || reUnit.MatchString(g[3]) {
			return g[1] + g[2] + " " + g[3]
		}
		return m
	}))
	for _, n := range digits {
		out[strings.TrimSuffix(n.Norm, "%")] = true
	}
	return out
}

var (
	reDigits = regexp.MustCompile(`\d+`)
	reYear   = regexp.MustCompile(`^(?:19|20)\d\d$`)
	// "3PL", "2FA", "1on1" and "2nd" are no quantities; "50TL" is one.
	reNameSuffix   = regexp.MustCompile(`^(?:\p{Lu}{2,3}|on|st|nd|rd|th)$`)
	reUnit         = regexp.MustCompile(`(?i)^(?:tl|try|usd|eur|gbp|kg|gr|mg|lt|ml|km|cm|mm|m2|gb|mb|tb|kb|ms|sn|dk|kw|kwh|mw|db|hz|khz|mhz|ghz|adet|bin|milyon)$`)
	reNameEnding   = regexp.MustCompile(`([\p{L}\d])['’]\p{L}+`) // "2024'ten", "Bilkent'ten"
	reGluedUnit    = regexp.MustCompile(`(^|[\s(~+-])(\d[\d.,]*)(\p{L}{2,})`)
	reYuzde        = regexp.MustCompile(`(?i)\by[üu]zde\s+(\d)`)
	rePercent      = regexp.MustCompile(`(?i)(\d)\s*(?:percent|per cent)\b`)
	reRange        = regexp.MustCompile(`%\s?(\d[\d.,]*)\s?[-–]\s?(\d+)\b%?|\b(\d[\d.,]*)\s?(?:[-–]|to|ila)\s?(\d+(?:[.,]\d+)?)%`)
	reSpacePercent = regexp.MustCompile(`(\d) %(\D|$)`)
)

// percentSigns writes every percentage with its sign: "yüzde 40", "40 percent"
// and both ends of "%15-20".
func percentSigns(s string) string {
	s = reSpacePercent.ReplaceAllString(s, "$1%$2")
	s = rePercent.ReplaceAllString(reYuzde.ReplaceAllString(s, "%$1"), "$1%")
	return reRange.ReplaceAllStringFunc(s, func(m string) string {
		g := reRange.FindStringSubmatch(m)
		from, to := g[1]+g[3], g[2]+g[4]
		if reYear.MatchString(from) || reYear.MatchString(to) {
			return m // "In 2023 - 40% fewer errors"
		}
		return "%" + from + " – %" + to
	})
}

// NumbersIn extracts numbers, percentages and number words. Digits glued to
// letters ("C++98", "HTTP/1.1", "3D", "S3") are part of a name, not a claim.
func NumbersIn(s string) []Number {
	out, rest := digitNumbers(s)
	words, _ := wordNumbers(reNameEnding.ReplaceAllString(rest, "$1"))
	return append(out, words...)
}

// digitNumbers reads the numbers written in digits; rest is s without the
// scale words that belong to them.
func digitNumbers(s string) (out []Number, rest string) {
	s = percentSigns(withHalves(reSpacedThousands.ReplaceAllStringFunc(s, func(m string) string {
		return m[:1] + reSpaces.ReplaceAllString(m[1:len(m)-1], "") + m[len(m)-1:]
	})))
	// Month and day digits of a date are not quantities ("2025-07" grounds the
	// year, not a count of 7); months are checked by monthsIn.
	s = numericDate.ReplaceAllString(monthYear.ReplaceAllString(s, "$1"), "$1")
	rs := []rune(s)
	for i := 0; i < len(rs); {
		if !unicode.IsDigit(rs[i]) {
			i++
			continue
		}
		j := i
		for j < len(rs) && (unicode.IsDigit(rs[j]) || ((rs[j] == '.' || rs[j] == ',') && j+1 < len(rs) && unicode.IsDigit(rs[j+1]))) {
			j++
		}
		raw := string(rs[i:j])
		glued := i > 0 && (unicode.IsLetter(rs[i-1]) || rs[i-1] == '/' && i > 1 && unicode.IsLetter(rs[i-2]) ||
			rs[i-1] == '+' && i > 1 && (rs[i-2] == '+' || unicode.IsLetter(rs[i-2])))
		mult := 1.0
		suffix := ""
		pre := i - 1 // Turkish writes the sign first: "%40"
		if pre > 0 && rs[pre] == ' ' {
			pre--
		}
		if pre >= 0 && rs[pre] == '%' && (pre == 0 || !unicode.IsDigit(rs[pre-1])) {
			suffix = "%"
		} else if m, end := magnitudeAt(rs, j); end > 0 {
			// "1,5 milyon" and "1.5 million" are one number.
			mult, suffix = m, " "+strings.TrimSpace(string(rs[j:end]))
			for k := j; k < end; k++ {
				rs[k] = ' ' // consumed: not a number word of its own
			}
			j = end
		} else if j < len(rs) {
			switch rs[j] {
			case '%':
				suffix = "%"
				j++
			case 'k', 'K':
				if j+1 >= len(rs) || !unicode.IsLetter(rs[j+1]) {
					mult, suffix = 1000, "k"
					j++
				}
			case 'm', 'M':
				if j+1 >= len(rs) || !unicode.IsLetter(rs[j+1]) {
					mult, suffix = 1e6, "m"
					j++
				}
			case 'x', 'X':
				if j+1 >= len(rs) || !unicode.IsLetter(rs[j+1]) {
					suffix = "x"
					j++
				}
			}
		}
		// Letters right after the number ("3D", "5G", "2FA") make it a name.
		if suffix == "" && j < len(rs) && unicode.IsLetter(rs[j]) && !isOrdinalSuffix(rs, j) {
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j])) {
				j++
			}
			i = j
			continue
		}
		if !glued {
			if v, ok := parseNumber(raw); ok {
				out = append(out, Number{Raw: raw + suffix, Norm: strconv.FormatFloat(v*mult, 'f', -1, 64) + map[bool]string{true: "%", false: ""}[suffix == "%"]})
			}
		}
		i = j
	}
	return out, string(rs)
}

// reSpacedThousands finds "10 000", but no part of a date or a phone number.
var (
	reSpacedThousands = regexp.MustCompile(`(?:^[1-9]|[\s(₺$€£][1-9])\d{0,2}(?:[ \x{00A0}\x{2009}\x{202F}]\d{3})+(?:[^\d]|$)`)
	reSpaces          = regexp.MustCompile(`[ \x{00A0}\x{2009}\x{202F}]`)
	reHalf            = regexp.MustCompile(`(?i)(^|[^\p{L}\d])(?:(on|yirmi|otuz|k[ıi]rk|elli|altm[ıi][şs]|yetmi[şs]|seksen|doksan|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)[\s-]+)?(\d+|\p{L}+)(?:\s+bu[çc]uk|(\s+|-)and(?:\s+|-)a(?:\s+|-)half)([^\p{L}]|$)`)
	reHalfMillion     = regexp.MustCompile(`(?i)(^|[^\p{L}])(?:yar[ıi]m\s+(milyon|milyar)|half\s+an?\s+(million|billion))`)
)

// withHalves writes "2 buçuk milyon", "two and a half" and "half a million" in digits.
func withHalves(s string) string {
	s = reHalfMillion.ReplaceAllString(s, "${1}0.5 $2$3")
	return reHalf.ReplaceAllStringFunc(s, func(m string) string {
		g := reHalf.FindStringSubmatch(m)
		n, err := strconv.Atoi(g[3])
		if err != nil {
			if n = numberWords[textnorm.Fold(g[3])]; n == 0 || n > 100 {
				return m
			}
		}
		if g[4] != "" && strings.EqualFold(g[2], "on") { // "worked on two and a half million"
			return g[1] + g[2] + " " + strconv.Itoa(n) + ".5" + g[len(g)-1]
		}
		if g[2] != "" { // "on iki buçuk"
			if n >= 10 {
				return m
			}
			n += numberWords[textnorm.Fold(g[2])]
		}
		return g[1] + strconv.Itoa(n) + ".5" + g[len(g)-1]
	})
}

var (
	monthYear   = regexp.MustCompile(`\b(?:\d{1,2}[./-])?(?:0?[1-9]|1[0-2])[./-]((?:19|20)\d\d)\b`)
	numericDate = regexp.MustCompile(`\b((?:19|20)\d\d)-(?:0[1-9]|1[0-2])(?:-\d\d)?\b`)
)

// magnitudes are the scale words that multiply the digits before them.
var magnitudes = map[string]float64{
	"thousand": 1e3, "bin": 1e3, "million": 1e6, "milyon": 1e6, "billion": 1e9, "milyar": 1e9,
}

// binForms are the inflected forms of "bin"; a prefix match would also take
// "bina" and "bindi".
var binForms = map[string]bool{"bine": true, "bini": true, "binin": true, "binde": true, "binden": true, "binlik": true, "binlerce": true}

// magnitudeAt reads a scale word right after the digits that end at j and
// returns its factor and end index (0 when there is none). Turkish case
// endings are accepted on the longer words ("milyonluk").
func magnitudeAt(rs []rune, j int) (float64, int) {
	i := j
	for i < len(rs) && rs[i] == ' ' {
		i++
	}
	end := i
	for end < len(rs) && unicode.IsLetter(rs[end]) {
		end++
	}
	w := textnorm.Fold(string(rs[i:end]))
	for m, f := range magnitudes {
		if w == m || m == "bin" && binForms[w] || len(m) > 5 && strings.HasPrefix(w, m) {
			return f, end
		}
	}
	return 0, 0
}

// isOrdinalSuffix accepts "1st", "2nd", "3rd", "4th" and Turkish "3'ü"-style
// suffixes after an apostrophe (those start with an apostrophe, not a letter).
func isOrdinalSuffix(rs []rune, j int) bool {
	end := j
	for end < len(rs) && unicode.IsLetter(rs[end]) {
		end++
	}
	switch strings.ToLower(string(rs[j:end])) {
	case "st", "nd", "rd", "th":
		return true
	}
	return false
}

// parseNumber reads "1.234", "1,234", "3.5", "3,5", "10000" and drops
// thousands separators (a separator followed by exactly three digits and no
// other separator is a thousands separator). Of several, a last one of the
// other kind is the decimal sign ("1,250,000.00").
func parseNumber(raw string) (float64, bool) {
	if strings.ContainsAny(raw, ".,") {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '.' || r == ',' })
		if len(parts) == 2 && len(parts[1]) == 3 && len(parts[0]) <= 3 && len(parts[0]) > 0 {
			raw = parts[0] + parts[1]
		} else if i := strings.LastIndexAny(raw, ".,"); len(parts) > 2 && !strings.Contains(raw[:i], raw[i:i+1]) {
			raw = strings.Join(parts[:len(parts)-1], "") + "." + parts[len(parts)-1]
		} else if len(parts) > 2 {
			raw = strings.Join(parts, "")
		} else {
			raw = strings.ReplaceAll(raw, ",", ".")
		}
	}
	v, err := strconv.ParseFloat(raw, 64)
	return v, err == nil
}

// Word is one token of a text, with the traits the validator reads off it.
type Word struct {
	Text          string
	Proper        bool // capitalised or all-caps (>= 2 letters), not a number
	Acronym       bool
	Suffixed      bool // "Google'da": in Turkish only names take the apostrophe
	SentenceStart bool
}

// Tokenize splits into letter/digit runs. An apostrophe ends a word
// ("Google'da" -> "Google") and so does a hyphen.
func Tokenize(s string) []Word {
	var out []Word
	rs := []rune(s)
	start := true // sentence start
	for i := 0; i < len(rs); {
		r := rs[i]
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			j := i
			letters, upper := 0, 0
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j])) {
				if unicode.IsLetter(rs[j]) {
					letters++
					if unicode.IsUpper(rs[j]) {
						upper++
					}
				}
				j++
			}
			t := string(rs[i:j])
			w := Word{Text: t, SentenceStart: start}
			if letters > 0 && unicode.IsUpper(rs[i]) {
				w.Proper = true
				w.Acronym = letters >= 2 && upper == letters
				w.Suffixed = turkishSuffix(rs[j:])
			}
			out = append(out, w)
			start = false
			i = j
			continue
		}
		switch r {
		case '.', '!', '?', ':', ';', '\n', '•', '–', '—':
			// "3.5" and "Node.js" never reach here: digits/letters were consumed
			// as separate tokens, so only treat a dot followed by space as a stop.
			if r != '.' || i+1 >= len(rs) || unicode.IsSpace(rs[i+1]) {
				start = true
			}
		}
		i++
	}
	return out
}

// turkishSuffix reports whether rest, the text behind a word, starts with an
// apostrophe and a suffix that is not an English one ("It's", "We've").
func turkishSuffix(rest []rune) bool {
	if len(rest) < 2 || rest[0] != '\'' && rest[0] != '’' {
		return false
	}
	n := 1
	for n < len(rest) && unicode.IsLower(rest[n]) {
		n++
	}
	switch string(rest[1:n]) {
	case "", "s", "t", "d", "m", "re", "ve", "ll":
		return false
	}
	return true
}
