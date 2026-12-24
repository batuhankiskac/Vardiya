package apply

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Flag kinds.
const (
	FlagNumber    = "number"    // number, percentage or year not in the source
	FlagDate      = "date"      // month name not in the source
	FlagTech      = "tech"      // technology name not in the source
	FlagProper    = "proper"    // capitalised name or acronym not in the source
	FlagInflation = "inflation" // seniority / leadership wording not in the source
	FlagBanned    = "banned"    // generic AI phrase
	FlagLength    = "length"    // too many words
	FlagEntail    = "entail"    // the entailment check disagrees
	FlagNoSource  = "nosource"  // output item without a valid fact ID
)

// Severities. "error" = the text claims something the profile does not say;
// "warn" = the claim exists elsewhere in the profile or the posting, so it is
// probably a mix-up or a harmless mention the user should look at.
const (
	SevError = "error"
	SevWarn  = "warn"
)

// Flag is one finding about a generated text. Messages are Turkish: the user
// sees them next to the text.
type Flag struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Term     string `json:"term"`
	Message  string `json:"message"`
}

// Corpus is what a text may be grounded on.
//   - Source: the cited facts (text, tech, parent item header). Anything here is fine.
//   - Profile: the whole profile. A claim found only here is a warning (taken from another fact).
//   - Job: the posting (company, title, description). Allowed for names and
//     numbers the letter mentions about the employer; a technology found only
//     here is a warning in prose and an error in a CV bullet (never claim a
//     skill because the posting asks for it).
type Corpus struct {
	Source  []string
	Profile []string
	Job     []string
	// JobCounts says whether Job grounds proper nouns and numbers (letters, answers).
	JobCounts bool
	JobTitle  string // title of the posting a letter or answer is for
	// Contact holds the e-mail, phone and links: grounding for names, never for
	// quantities. ContactIsSource says the text may name them freely (letters).
	Contact         []string
	ContactIsSource bool
	// Stated knows the right lengths of time ("for seven years").
	Stated grounding.Stated
}

type hay struct {
	orig   string
	folded string
	words  map[string]bool // folded word stems
	nums   map[string]bool
	months map[int]bool
}

func newHay(parts []string, contact ...string) *hay {
	h := &hay{orig: strings.Join(append(append([]string{}, parts...), contact...), "\n")}
	h.folded = textnorm.Fold(h.orig)
	h.words = map[string]bool{}
	for _, w := range grounding.Tokenize(h.orig) {
		h.words[stem(textnorm.Fold(w.Text))] = true
	}
	h.nums = grounding.GroundNumbers(strings.Join(parts, "\n"))
	h.months = map[int]bool{}
	for m := range monthsIn(h.orig) {
		h.months[m] = true
	}
	return h
}

// languageLands (folded) are the countries whose English name does not begin
// like that of their language, as "Germany" does.
var languageLands = map[string]string{"English": "england", "French": "france", "Spanish": "spain", "Arabic": "arab", "Italian": "italy", "Russian": "russia",
	"Chinese": "china", "Portuguese": "portugal", "Dutch": "netherlands", "Greek": "greece", "Ukrainian": "ukraine", "Polish": "poland", "Swedish": "sweden",
	"Norwegian": "norway", "Danish": "denmark", "Finnish": "finland", "Hungarian": "hungary"}

// hasLanguage reports whether the hay names the language, its country, or its
// people in Turkish ("Alman müşteriler" is translated as "German customers").
func (h *hay) hasLanguage(tr, en string) bool {
	root := []rune(textnorm.Fold(tr))
	root = root[:min(5, len(root)-2)] // without "-ca"
	keys := []string{string(root), textnorm.Fold(en)}
	if land := languageLands[en]; land != "" {
		keys = append(keys, land)
	}
	return hasKeyword(h.folded, keys)
}

// Check validates one generated text against the corpus. Pure function: no I/O.
func Check(lx *Lexicon, text string, c Corpus) []Flag {
	src, prof, job := newHay(c.Source), newHay(c.Profile, c.Contact...), newHay(c.Job)
	if c.ContactIsSource {
		src = newHay(c.Source, c.Contact...)
	}
	var flags []Flag
	seen := map[string]bool{}
	add := func(f Flag) {
		k := f.Kind + "|" + f.Term
		if !seen[k] {
			seen[k] = true
			flags = append(flags, f)
		}
	}

	// Numbers, percentages, years.
	for _, n := range grounding.NumbersIn(c.Stated.WithoutYears(withoutContact(text, c.Contact))) {
		switch {
		case src.nums[n.Norm]:
		case prof.nums[n.Norm]:
			add(Flag{FlagNumber, SevWarn, n.Raw, i18n.L("apply.isNotInTheSource", n.Raw)})
		case c.JobCounts && job.nums[n.Norm]:
			add(Flag{FlagNumber, SevWarn, n.Raw, i18n.L("apply.isNotInTheProfile", n.Raw)})
		default:
			add(Flag{FlagNumber, SevError, n.Raw, i18n.L("apply.isNotInTheProfile2", n.Raw)})
		}
	}

	// Month names ("Temmuz", "July").
	for m, raw := range monthsIn(text) {
		if src.months[m] || monthNumberIn(c.Source, m) {
			continue
		}
		sev := SevError
		if prof.months[m] || monthNumberIn(c.Profile, m) {
			sev = SevWarn
		}
		add(Flag{FlagDate, sev, raw, i18n.L("apply.theMonthDoesNotAppear", raw)})
	}

	// Technologies.
	techSpans := map[string]bool{}
	for _, t := range detectTech(lx, text) {
		for _, w := range grounding.Tokenize(t.display) {
			techSpans[stem(textnorm.Fold(w.Text))] = true
		}
		g := lx.groupOf(t.folded)
		switch {
		case hasTechGroup(lx, src, g):
		case hasTechGroup(lx, prof, g):
			add(Flag{FlagTech, SevWarn, t.display, i18n.L("apply.flag.notInFact", t.display)})
		case c.JobCounts && hasTechGroup(lx, job, g):
			add(Flag{FlagTech, SevWarn, t.display, i18n.L("apply.isNotInYourProfile", t.display)})
		default:
			add(Flag{FlagTech, SevError, t.display, i18n.L("apply.isNotInTheProfile3", t.display)})
		}
	}

	// Capitalised names and acronyms that are not technologies.
	for _, w := range grounding.Tokenize(text) {
		if !w.Proper {
			continue
		}
		f := textnorm.Fold(w.Text)
		st := stem(f)
		if tr, en, ok := profile.SpokenLanguage(w.Text); ok && !(w.SentenceStart && f == "polish") { // the verb
			if en != "Turkish" && !src.hasLanguage(tr, en) && !prof.hasLanguage(tr, en) {
				sev, msg := SevError, "apply.flag.unknownName"
				if c.JobCounts && job.hasLanguage(tr, en) {
					sev, msg = SevWarn, "apply.isNotInYourProfile"
				}
				add(Flag{FlagProper, sev, w.Text, i18n.L(msg, w.Text)})
			}
			continue
		}
		if w.SentenceStart && !w.Acronym && !w.Suffixed {
			continue
		}
		if techSpans[st] || stopProper[f] || len([]rune(f)) < 2 {
			continue
		}
		if _, isMonth := monthNames[f]; isMonth {
			continue // reported as a date, not as a name
		}
		switch {
		case src.words[st]:
		case c.JobCounts && job.words[st]:
		case genericCVWords[f] || translatedIn(src, st):
			// plain translation of a cited fact's word / section heading
		case prof.words[st]:
			add(Flag{FlagProper, SevWarn, w.Text, i18n.L("apply.isNotInTheSource", w.Text)})
		case translatedIn(prof, st):
			add(Flag{FlagProper, SevWarn, w.Text, i18n.L("apply.isNotInTheSource2", w.Text)})
		default:
			add(Flag{FlagProper, SevError, w.Text, i18n.L("apply.flag.unknownName", w.Text)})
		}
	}

	// Seniority and leadership inflation. The title of the posting is quoted,
	// not claimed.
	folded := " " + textnorm.Fold(text) + " "
	claims := folded
	if t := strings.TrimSpace(textnorm.Fold(c.JobTitle)); t != "" {
		claims = strings.ReplaceAll(folded, t, " ")
	}
	for _, w := range inflationWords {
		if strings.Contains(claims, " "+w+" ") || strings.Contains(claims, " "+w) && len(w) >= 6 {
			if !hasInflation(src.folded, w) && !hasInflation(prof.folded, w) && !sameWords(claims, src.folded+" "+prof.folded, w) {
				add(Flag{FlagInflation, SevWarn, w, i18n.L("apply.flag.inflated", w)})
			}
		}
	}

	for _, p := range BannedPhrases {
		if strings.Contains(folded, textnorm.Fold(p)) {
			add(Flag{FlagBanned, SevError, p, i18n.L("apply.genericPhraseReplaceItWith", p)})
		}
	}
	return flags
}

// HasErrors reports whether any flag is an error.
func HasErrors(fs []Flag) bool {
	for _, f := range fs {
		if f.Severity == SevError {
			return true
		}
	}
	return false
}

// WordCount counts whitespace separated words.
func WordCount(s string) int { return len(strings.Fields(s)) }

// BannedPhrases are generic cover-letter / answer clichés. Matching is on
// folded text, so Turkish diacritics and case do not matter. Kept short and
// literal on purpose: it is a tripwire, not a style checker.
var BannedPhrases = []string{
	// English
	"I am writing to express my interest", "I am excited to apply", "I am thrilled", "I am passionate about", "passionate about",
	"fast learner", "quick learner", "team player", "hard-working", "hardworking", "dynamic team", "dynamic environment",
	"fast-paced environment", "perfect opportunity", "great opportunity to grow", "valuable contribution", "I believe I would be a great fit",
	"leverage my skills", "synergy", "cutting-edge", "state-of-the-art", "results-driven", "detail-oriented", "go-getter", "think outside the box",
	"proven track record", "I look forward to hearing from you", "to whom it may concern",
	// Turkish
	"ilginizi çekmek isterim", "başvurmak istiyorum", "tutkuluyum", "tutkuyla", "dinamik ekibinize", "dinamik bir ekip", "dinamik ortam",
	"değerli bir katkı", "kendimi geliştirmek için mükemmel", "kendimi geliştirme fırsatı", "hızlı öğrenen", "takım oyuncusu", "takım çalışmasına yatkın",
	"sonuç odaklı", "sizlerle çalışmak büyük bir", "büyük bir heyecanla", "şirketinizde çalışmak istiyorum", "ekibinize katılmaktan", "kendimi ifade etmek",
	"çözüm odaklı", "analitik düşünce yapım",
}

// inflationWords (folded) hint at claims of seniority; "led", "lead" are
// matched as whole words, longer ones also as prefixes ("yönettim").
var inflationWords = []string{
	"expert", "senior", "lead", "led", "leader", "leadership", "managed", "spearheaded", "architected", "principal", "head of",
	"uzman", "lider", "yonetti", "yonettim", "sorumlusu", "kidemli", "mimari",
}

// inflationSame groups the words that say the same thing: "yönetti" on the
// profile supports "Managed" and "yönettim".
var inflationSame = [][]string{
	{"managed", "manage", "managing", "manages", "yonetti", "yonettim", "yonettig", "yonetiyor"},
	{"lead", "led", "leader", "leadership", "lider", "liderlik"},
	{"expert", "uzman"},
	{"senior", "kidemli"},
}

// sameWords reports whether every word of claims that starts with prefix is in
// source as it is ("expertise").
func sameWords(claims, source, prefix string) bool {
	have := strings.FieldsFunc(source, notWord)
	found := false
	for _, w := range strings.FieldsFunc(claims, notWord) {
		if strings.HasPrefix(w, prefix) {
			if !slices.Contains(have, w) {
				return false
			}
			found = true
		}
	}
	return found
}

func notWord(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// inflationSuffixed are the Turkish words that stand in a source with any
// ending ("Satış Uzmanı", "Takım Lideri", "yönetiyorum").
var inflationSuffixed = map[string]bool{"lider": true, "uzman": true, "yonettig": true, "yonetiyor": true}

func hasInflation(folded, w string) bool {
	words := []string{w}
	for _, g := range inflationSame {
		if slices.Contains(g, w) {
			words = g
		}
	}
	return slices.ContainsFunc(words, func(x string) bool {
		if inflationSuffixed[x] {
			return hasKeyword(folded, []string{x})
		}
		return len(termSpans(folded, x)) > 0
	})
}

// stopProper are capitalised words that are not claims: language and
// nationality names, weekdays, pronouns. Folded.
var stopProper = map[string]bool{
	"english": true, "turkish": true, "turkiye": true, "turkce": true, "ingilizce": true, "almanca": true, "fransizca": true, "german": true,
	"french": true, "spanish": true, "arabic": true, "monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true,
	"saturday": true, "sunday": true, "pazartesi": true, "sali": true, "carsamba": true, "persembe": true, "cuma": true, "cumartesi": true,
	"pazar": true, "dear": true, "sincerely": true, "regards": true, "best": true, "kind": true, "sayin": true, "saygilarimla": true,
	"merhaba": true, "hello": true, "hi": true, "thank": true, "thanks": true, "tesekkurler": true, "tesekkur": true, "internship": true,
	"intern": true, "stajyer": true, "staj": true, "cv": true, "gno": true, "gpa": true, "lisans": true, "bachelor": true, "university": true,
	"universitesi": true, "hiring": true, "team": true, "manager": true, "recruiter": true, "recruiting": true, "human": true, "resources": true,
	"talent": true, "department": true, "yetkilisi": true, "insan": true, "kaynaklari": true, "ekibi": true, "yoneticisi": true, "isveren": true, "ekibine": true, "mr": true, "ms": true, "mrs": true, "sn": true, "bay": true, "bayan": true, "ik": true, "hr": true, "ceo": false,
	"yetkili": true, "yetkililer": true, "yetkilileri": true, "ilgili": true, "ilgililer": true, "departmani": true, "mudurlugu": true, "birimi": true, "sir": true, "madam": true, "committee": true,
}

var (
	phoneLike = regexp.MustCompile(`\+?\d[\d ()./-]{7,}\d`)
)

var reLinkEdge = regexp.MustCompile(`(?i)^(https?://)?(www\.)?|/+$`)

// withoutContact blanks the candidate's own contact details in text, so quoting
// a phone number is not read as a claim.
func withoutContact(text string, contact []string) string {
	digits := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, s)
	}
	tail := func(s string) string { return s[max(0, len(s)-10):] }
	for _, c := range contact {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		text = strings.ReplaceAll(text, c, " ")
		// The own link is often written without scheme, "www." or last slash.
		if core := reLinkEdge.ReplaceAllString(c, ""); strings.Contains(core, "/") {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(core)).ReplaceAllString(text, " ")
		}
		if d := digits(c); len(d) >= 9 {
			text = phoneLike.ReplaceAllStringFunc(text, func(m string) string {
				if tail(digits(m)) == tail(d) {
					return " "
				}
				return m
			})
		}
	}
	return text
}

// ---- months ----------------------------------------------------------

var monthNames = map[string]int{
	"january": 1, "february": 2, "march": 3, "april": 4, "june": 6, "july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12,
	"ocak": 1, "subat": 2, "mart": 3, "nisan": 4, "mayis": 5, "haziran": 6, "temmuz": 7, "agustos": 8, "eylul": 9, "ekim": 10, "kasim": 11, "aralik": 12,
}

// shortMonths only count when followed by a year ("Jun 2025"), because
// "mar", "may" and "sep" are ordinary words or abbreviations.
var shortMonths = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
	"oca": 1, "sub": 2, "nis": 4, "haz": 6, "tem": 7, "agu": 8, "eyl": 9, "eki": 10, "kas": 11, "ara": 12,
}

// monthsIn maps month number -> the raw month word found in s.
func monthsIn(s string) map[int]string {
	out := map[int]string{}
	ws := grounding.Tokenize(s)
	for i, w := range ws {
		f := textnorm.Fold(w.Text)
		if m, ok := monthNames[f]; ok {
			// "Mart" and "Nisan" are also ordinary Turkish words; they only
			// count as months when capitalised or followed by a year.
			out[m] = w.Text
			continue
		}
		if m, ok := shortMonths[f]; ok && i+1 < len(ws) && isYear(ws[i+1].Text) {
			out[m] = w.Text
		}
	}
	return out
}

func isYear(s string) bool {
	if len(s) != 4 {
		return false
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1950 && n <= 2100
}

// monthNumberIn reports whether any part holds a numeric date with month m
// ("07/2025", "2025-07", "07.2025").
func monthNumberIn(parts []string, m int) bool {
	for _, p := range parts {
		rs := []rune(p)
		for i := 0; i+6 < len(rs); i++ {
			// MM/YYYY, MM.YYYY, MM-YYYY
			if isDigits(rs[i:i+2]) && (rs[i+2] == '/' || rs[i+2] == '.' || rs[i+2] == '-') && isDigits(rs[i+3:i+7]) {
				if n, _ := strconv.Atoi(string(rs[i : i+2])); n == m {
					return true
				}
			}
			// YYYY-MM
			if i+7 <= len(rs) && isDigits(rs[i:i+4]) && rs[i+4] == '-' && isDigits(rs[i+5:i+7]) {
				if n, _ := strconv.Atoi(string(rs[i+5 : i+7])); n == m {
					return true
				}
			}
		}
	}
	return false
}

func isDigits(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return len(rs) > 0
}

// ---- words and technology --------------------------------------------

// stem shortens a folded word to 5 runes so Turkish suffixes and English
// plurals ("Docker'ı", "APIs") still match their base form.
func stem(f string) string {
	r := []rune(f)
	if len(r) > 5 {
		return string(r[:5])
	}
	return f
}

type techHit struct {
	folded  string
	display string
}

// detectTech finds known technology names in text, longest names first, and
// masks each match so "Spring Boot" is not also read as "Spring".
func detectTech(lx *Lexicon, text string) []techHit {
	folded := textnorm.Fold(text)
	masked := []rune(folded)
	var hits []techHit
	seen := map[string]bool{}
	for _, t := range lx.terms {
		if len([]rune(t)) <= 2 && !ambiguousTech[t] {
			continue // "ts", "js", "ml" aliases are too short to trust as detections
		}
		if lx.quiet[t] {
			continue // ordinary professional phrase: synonym matching only
		}
		for _, sp := range termSpans(string(masked), t) {
			if ambiguousTech[t] && everydayUse(text, folded, sp) || everydayTech[t] && !originalCapitalised(text, folded, sp[0]) {
				continue
			}
			for k := sp[0]; k < sp[1]; k++ {
				masked[k] = ' '
			}
			if !seen[t] {
				seen[t] = true
				hits = append(hits, techHit{folded: t, display: lx.canon[t]})
			}
		}
	}
	return hits
}

// everydayUse reports that an ambiguous name at sp is not the technology: it is
// written in lower case, or it is a letter of "R&D", "R & D" or "D&R".
func everydayUse(orig, folded string, sp [2]int) bool {
	if !originalCapitalised(orig, folded, sp[0]) {
		return true
	}
	rs := []rune(folded)
	after := string(rs[sp[1]:min(len(rs), sp[1]+5)])
	return strings.HasPrefix(after, "&") || sp[0] > 0 && rs[sp[0]-1] == '&' ||
		strings.HasPrefix(after, " & d") && (len(after) == 4 || !unicode.IsLetter([]rune(after)[4]))
}

// originalCapitalised tells whether the rune at position pos of the folded
// text starts an upper-case word in the original text. Folding can change
// the rune count only for "i̇" (two runes), which we ignore; positions are
// compared by rune index.
func originalCapitalised(orig, folded string, pos int) bool {
	o := []rune(orig)
	if pos >= len(o) {
		return false
	}
	return unicode.IsUpper(o[pos])
}

// termSpans returns rune spans of whole-word occurrences of term in hay.
func termSpans(hay, term string) [][2]int {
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

// hasTechGroup reports whether the hay mentions any member of the synonym group.
func hasTechGroup(lx *Lexicon, h *hay, group string) bool {
	if h.folded == "" {
		return false
	}
	for t := range lx.canon {
		if lx.groupOf(t) != group {
			continue
		}
		for _, sp := range termSpans(h.folded, t) {
			if ambiguousTech[t] && everydayUse(h.orig, h.folded, sp) {
				continue
			}
			return true
		}
	}
	return false
}
