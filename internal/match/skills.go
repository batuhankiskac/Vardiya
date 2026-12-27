package match

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// localSkill is a profile skill or licence and the ways a posting may write it.
type localSkill struct {
	name    string
	forms   []skillForm
	driving []string // the classes of a driving licence, which has no forms
}

// skillForm is one spelling. A name that is also an everyday word ("Go", "R",
// "Access") is looked for as written, any other by its words.
type skillForm struct {
	words []word
	exact string
}

var (
	// everydaySkills are everyday words beside those the CV checks know.
	everydaySkills = wordSet("access teams notion slack linear sketch make next nest windows forms paint planner publisher exchange edge premiere animate")
	// listOnly are names a capital letter does not show ("Next steps").
	listOnly = wordSet("next nest")
	// turkishNouns are everyday words of a Turkish posting too; the other
	// everyday names are English words, which a Turkish posting has no use for.
	turkishNouns = wordSet("logo mikro")
	// toolWords are names that show, next to an everyday word, that a list of
	// tools is meant ("word, excel", "java and spring").
	toolWords = `(?:excel|word|powerpoint|outlook|sql|sap|python|java|javascript|typescript|react|angular|vue|node|html|css|docker|kubernetes|aws|azure|git|linux|photoshop|illustrator|indesign|autocad|solidworks|php|kotlin|swift|rust|ruby|spring|django|flask|express|power bi|tableau|jira|figma)`
	listed    = `\s*(?:,|/|&|\+|\band\b|\bor\b|\bve\b|\bveya\b)\s*`
	toolLeft  = regexp.MustCompile(`(?:\b` + toolWords + listed + `|\b(?:ms|microsoft|adobe) )$`)
	toolRight = regexp.MustCompile(`^(?:` + listed + toolWords + `\b|\.js\b| boot\b| program)`)
	// nameEnds: "SQL and access to a car" goes on, a list does not.
	nameEnds = regexp.MustCompile(`^(?:$|\W*$|\s*[^\p{L}\d\s]|\s+(?:and|or|ve|veya|skill|knowledge|experience|proficien|bil|kullan|program)|\s*\n)`)
	// usedLeft says so for the names that are hardly ever nouns.
	usedLeft = regexp.MustCompile(`\b(?:with|using|in|of|proficient in|knowledge of) $`)
	usedAs   = wordSet("excel react outlook flask canva")

	vendor     = regexp.MustCompile(`^(?:microsoft|ms|adobe|apache) (.+)$`)
	vendorOnly = wordSet("office project cloud reader store") // say nothing without the vendor
	brackets   = regexp.MustCompile(`\([^)]*\)`)
	dotJS      = regexp.MustCompile(`([\p{L}\d])\.js\b`)
	jsNames    = wordSet("react vue node next express angular nest")
	shortNames = map[string]string{"go": "golang", "golang": "go", "postgresql": "postgres", "postgres": "postgresql"}
)

// oneName joins names whose parts mean something else, and folds two spellings of one.
var oneName = strings.NewReplacer("insan kaynak", "insankaynak", "microsoft ", "ms ", "ci / cd", "ci/cd", "ci-cd", "ci/cd")

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

func newLocalSkill(name string, others ...string) (localSkill, bool) {
	s := localSkill{name: name}
	seen := map[string]bool{}
	var add func(string)
	add = func(o string) {
		o = strings.TrimSpace(o)
		fold := textnorm.Fold(o)
		if fold == "" || seen[fold] {
			return
		}
		seen[fold] = true
		if grounding.AmbiguousNames[fold] || grounding.EverydayNames[fold] || everydaySkills[fold] {
			s.forms = append(s.forms, skillForm{exact: fold})
		} else {
			if words := splitWords(fold); len(words) > 0 {
				s.forms = append(s.forms, skillForm{words: words})
			}
		}
		if o := shortNames[fold]; o != "" {
			add(o)
		}
		// "Excel (ileri)", "Word/Excel", "Microsoft Excel", "React.js"
		if b := brackets.ReplaceAllString(o, " "); b != o {
			add(b)
		}
		if parts := strings.FieldsFunc(symbolReplacer.Replace(fold), func(r rune) bool { return r == '/' || r == ',' }); len(parts) > 1 &&
			!slices.ContainsFunc(parts, func(p string) bool {
				return len(strings.TrimSpace(p)) < 3 || strings.Contains(strings.TrimSpace(p), " ")
			}) {
			for _, p := range parts {
				add(p)
			}
		}
		if m := vendor.FindStringSubmatch(fold); m != nil && !vendorOnly[m[1]] {
			add(m[1])
		}
		if base := strings.TrimSuffix(strings.TrimSuffix(fold, "js"), "."); base != fold && jsNames[base] {
			add(base)
		} else if jsNames[fold] {
			s.forms = append(s.forms, skillForm{words: splitWords(fold + "js")})
		}
	}
	for _, o := range append([]string{name}, others...) {
		add(o)
	}
	return s, len(s.forms) > 0
}

// licenceSkill is a licence. With a class only that class counts: a class B
// driver has no use for a posting that asks for class E.
func licenceSkill(l profile.Licence) (localSkill, bool) {
	if l.Class == "" {
		return newLocalSkill(l.Name, l.NameEN, l.NameTR)
	}
	names := []string{l.Name, l.NameEN, l.NameTR}
	if f := textnorm.Fold(strings.Join(names, " ")); strings.Contains(f, "surucu") || strings.Contains(f, "ehliyet") || strings.Contains(f, "driv") {
		classes := strings.Fields(textnorm.Key(l.Class))
		if slices.ContainsFunc(classes, driveClass.MatchString) {
			return localSkill{name: l.Name, driving: classes}, strings.TrimSpace(l.Name) != ""
		}
		s, ok := newLocalSkill(l.Class) // "SRC-2" says it alone
		s.name = l.Name
		return s, ok && strings.TrimSpace(l.Name) != ""
	}
	var forms []string
	for _, n := range names {
		if strings.TrimSpace(n) != "" {
			forms = append(forms, l.Class+" sınıfı "+n, l.Class+" "+n, "class "+l.Class+" "+n, n+" "+l.Class, n+" class "+l.Class)
		}
	}
	if len(forms) == 0 {
		return localSkill{}, false
	}
	s, ok := newLocalSkill(forms[0], forms[1:]...)
	s.name = l.Name
	return s, ok && strings.TrimSpace(s.name) != ""
}

// word is one word of a posting and what stands before it.
type word struct {
	w, en string // en: its English form, see synonyms
	comma bool   // a comma: the words belong to two items
	end   bool   // the end of a sentence or line
	slash bool   // "MIG/MAG"
}

// splitWords splits folded text.
func splitWords(fold string) []word {
	rs := []rune(symbolReplacer.Replace(dotJS.ReplaceAllString(oneName.Replace(fold), "${1}js")))
	var out []word
	var cur word
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			cur.w = b.String()
			cur.en = inEnglish(cur.w)
			out = append(out, cur)
			cur = word{}
			b.Reset()
		}
	}
	for i, r := range rs {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		flush()
		switch r {
		case ',', '•', '|':
			cur.comma = true
		case ';', '!', '?', '\n':
			cur.end = true
		case '.':
			cur.end = cur.end || i+1 == len(rs) || unicode.IsSpace(rs[i+1])
		case '/', '&', '+':
			cur.slash = true
		}
	}
	flush()
	return out
}

// skillText is a posting prepared for looking up skills.
type skillText struct {
	orig, fold string
	words      []word
	runes      []rune // of fold
	turkish    bool
}

func newSkillText(s, language string) skillText {
	f := textnorm.Fold(s)
	return skillText{orig: s, fold: f, words: splitWords(f), runes: []rune(f), turkish: language == model.LanguageTR}
}

func (t skillText) mentions(s localSkill) bool {
	if s.driving != nil {
		return t.asksToDrive(s.driving)
	}
	return slices.ContainsFunc(s.forms, t.has)
}

func (t skillText) has(f skillForm) bool {
	if f.exact != "" {
		return slices.ContainsFunc(grounding.TermSpans(t.fold, f.exact), func(sp [2]int) bool { return t.names(f.exact, sp) })
	}
	for i := range t.words {
		if t.phraseAt(f.words, i) {
			return true
		}
	}
	return false
}

// names reports whether the everyday word at sp is the tool.
func (t skillText) names(name string, sp [2]int) bool {
	if !listOnly[name] && !grounding.EverydayUse(t.orig, t.fold, sp) {
		return true
	}
	if len(name) < 2 {
		return false
	}
	rs := t.runes
	left, right := string(rs[max(0, sp[0]-30):sp[0]]), string(rs[sp[1]:min(len(rs), sp[1]+30)])
	if strings.HasSuffix(left, " to ") { // "ready to go and excel"
		return false
	}
	return toolLeft.MatchString(left) && nameEnds.MatchString(right) || toolRight.MatchString(right) ||
		usedAs[name] && usedLeft.MatchString(left) ||
		t.turkish && len(name) > 2 && !turkishNouns[name]
}

// phraseAt looks for the words of a skill from position i on: side by side in
// either order, or with the other items of a list between them ("depo ve stok
// yönetimi", "MIG/MAG kaynağı").
func (t skillText) phraseAt(want []word, i int) bool {
	n := len(want)
	// One word or two: "AutoCAD" and "Auto CAD", "ilk yardım" and "ilkyardım".
	if n == 2 && len(want[0].w) > 1 && want[0].w[0] == t.words[i].w[0] && sameWord(word{w: want[0].w + want[1].w}, t.words[i], true) {
		return true
	}
	if first := want[0].w; n == 1 && first[0] == t.words[i].w[0] && (len(first) > 5 || unicode.IsDigit(rune(first[len(first)-1]))) && i+1 < len(t.words) && !t.words[i+1].comma && !t.words[i+1].end && !t.words[i+1].slash &&
		len(t.words[i].w) > 1 && sameWord(want[0], word{w: t.words[i].w + t.words[i+1].w}, false) {
		return true
	}
	last := func(k int) bool { return n > 1 && k == n-1 }
	if !sameWord(want[0], t.words[i], false) {
		// "drafting contracts" for "contract drafting"; a "management team" is no
		// "team management"
		return n == 2 && strings.HasSuffix(t.words[i].w, "ing") && i+1 < len(t.words) && !t.words[i+1].comma && !t.words[i+1].end && !t.words[i+1].slash &&
			sameWord(want[1], t.words[i], false) && sameWord(want[0], t.words[i+1], false)
	}
	pos := i
	for k := 1; k < n; k++ {
		next := -1
		linked := false
		for j := pos + 1; j < len(t.words) && j <= pos+5; j++ {
			w := t.words[j]
			if w.end {
				break
			}
			linked = linked && !w.comma || w.slash || listWords[w.w]
			if (j == pos+1 && !w.comma || linked) && sameWord(want[k], w, last(k)) {
				next = j
				break
			}
		}
		if next < 0 {
			return false
		}
		pos = next
	}
	return true
}

var (
	listWords  = wordSet("ve veya ile and or")
	classWord  = regexp.MustCompile(`^(?:sinif|class|categor|kategori|tip)`)
	driveClass = regexp.MustCompile(`^(?:m|a[12]?|b1?|c1?|ce|d1?|e|f|g)$`)
)

// licenceAt reports whether a driving licence is named at i, and where the name
// ends.
func (t skillText) licenceAt(i int) (int, bool) {
	at := func(k int) string {
		if k < 0 || k >= len(t.words) {
			return ""
		}
		return t.words[k].w
	}
	switch w := at(i); {
	case strings.HasPrefix(w, "ehliyetsiz"):
		return i, false
	case strings.HasPrefix(w, "ehliyet"):
		// Legal and professional capacity are "ehliyet" too.
		prev := at(i - 1)
		return i, !strings.HasPrefix(prev, "fiil") && !strings.HasPrefix(prev, "mesleki") && !strings.HasPrefix(prev, "hukuki") && !strings.HasPrefix(prev, "hak") &&
			(!strings.HasPrefix(prev, "kullan") || !strings.HasPrefix(at(i-2), "hak"))
	case w == "surucu":
		return i + 1, strings.HasPrefix(at(i+1), "belge") || strings.HasPrefix(at(i+1), "ehliyet") && at(i+1) != "ehliyetsiz"
	case strings.HasPrefix(w, "driv"):
		if at(i+1) == "s" {
			return i + 2, strings.HasPrefix(at(i+2), "licen")
		}
		return i + 1, strings.HasPrefix(at(i+1), "licen")
	}
	return i, false
}

// classAt reports whether the word at k is a class of the licence named from i
// to end. A single letter is one only next to the licence, the word "class" or
// another class ("e.g.", "a driving licence").
func (t skillText) classAt(k, i, end int) bool {
	c := t.words[k].w
	if !driveClass.MatchString(c) || k >= i && k <= end {
		return false
	}
	if len(c) > 1 {
		return true
	}
	if c == "e" && k+1 < len(t.words) && t.words[k+1].w == "g" || c == "g" && t.words[max(0, k-1)].w == "e" {
		return false
	}
	english := strings.HasPrefix(t.words[i].w, "driv")
	for _, step := range []int{-1, 1} {
		for n := k + step; n >= 0 && n < len(t.words); n += step {
			w := t.words[n].w
			if classWord.MatchString(w) {
				if c != "a" || !english || step < 0 || n+1 >= len(t.words) || !driveClass.MatchString(t.words[n+1].w) {
					return true // else "a class C licence"
				}
				break
			}
			if n >= i && n <= end {
				if c != "a" || !english {
					return true
				}
				break
			}
			if !driveClass.MatchString(w) && !listWords[w] {
				break
			}
		}
	}
	return false
}

// asksToDrive finds a driving licence that names one of the classes, or none.
func (t skillText) asksToDrive(classes []string) bool {
	for i := range t.words {
		end, ok := t.licenceAt(i)
		if !ok {
			continue
		}
		from, to := i, end
		for from > 0 && i-from < 6 && !t.words[from].end {
			from--
		}
		for to+1 < len(t.words) && to-end < 4 && !t.words[to+1].end {
			to++
		}
		named, ours := false, false
		for k := from; k <= to; k++ {
			if t.classAt(k, i, end) {
				named = true
				ours = ours || slices.Contains(classes, t.words[k].w)
			}
		}
		if !named || ours {
			return true
		}
	}
	return false
}

// wordEnding is what may follow a word in a posting: a plural, a possessive
// and a case ending ("bakımlarında", "patients"), or a version ("HTML5").
var wordEnding = regexp.MustCompile(`^(?:e?s|\d+|(?:l[ae]r)?(?:s?[iu]|[iu][mn]|n[iu]n|[iu]?[mn][iu]z)?(?:s?[iu]n(?:d[ae]n?|[ae]|[iu]n?)|[iu]n|[dt][ae]n?|y?[ae]|y[iu]|y?l[ae])?(?:k[iu])?)?$`)

// shortEnding follows a short noun, which must carry the possessive.
var shortEnding = regexp.MustCompile(`^(?:l[ae]r)?[iu]$`)

// ownEnding is what the skill's own spelling may add to the shared part: a
// plural, and on the last word of a phrase the possessive of a compound
// ("bakımı"). Alone, "Mimari" is another word than "mimar".
func ownEnding(rest string, possessive bool) bool {
	return rest == "" || rest == "s" || possessive && slices.Contains([]string{"i", "u", "si", "su", "leri", "lari"}, rest)
}

// sameWord compares a word of a skill with one of a posting (both folded) up to
// their endings. Unlike stem it does not take "excellent" for "Excel".
func sameWord(s, t word, possessive bool) bool {
	skill, text := s.w, t.w
	if skill == text || s.en != "" && s.en == t.en {
		return true
	}
	if skill[0] != text[0] {
		return false
	}
	if possessive { // the last word of a phrase
		if base := strings.TrimRight(skill, "iu"); base != skill && len(base) >= 2 && len(base) < 4 && strings.HasPrefix(text, base) && shortEnding.MatchString(text[len(base):]) {
			return true // "hamur işi", "hamur işleri"
		}
		if verb := strings.TrimSuffix(strings.TrimSuffix(skill, "ma"), "me"); verb != skill && len(verb) >= 4 && strings.HasPrefix(text, verb) {
			return true // "hazırlama", "hazırlanması", "hazırlayan"
		}
	}
	if y, ok := strings.CutSuffix(text, "ies"); ok && skill == y+"y" {
		return true
	}
	n := 0
	for n < len(skill) && n < len(text) && (skill[n] == text[n] || n >= 3 && softened(skill[n:], text[n:])) {
		n++
	}
	if n == len(skill) && n >= 3 && (text[n:] == "s" || n < len(text) && text[n] >= '0' && text[n] <= '9') {
		return wordEnding.MatchString(text[n:]) // "APIs", "HTML5"
	}
	for ; n >= 4; n-- {
		if n < 5 && n < min(len(skill), len(text)) {
			break // too little in common, unless it is the whole word
		}
		if ownEnding(skill[n:], possessive) && wordEnding.MatchString(text[n:]) {
			return true
		}
	}
	return false
}

// softened: a final p, t or k becomes b, d or g before a vowel ("kitap",
// "kitabı"); a and b start at that letter.
func softened(a, b string) bool {
	pair := func(hard, soft string) bool {
		return len(hard) == 1 && len(soft) > 1 && strings.Contains("pb td kg", hard+soft[:1]) && strings.ContainsRune("iuae", rune(soft[1]))
	}
	return pair(a, b) || pair(b, a)
}

// inEnglish folds Turkish posting vocabulary onto the English word.
func inEnglish(w string) string {
	if syn, ok := synonyms[w]; ok {
		return syn
	}
	for _, end := range possessives {
		if syn, ok := synonyms[strings.TrimSuffix(w, end)]; ok {
			return syn
		}
	}
	return w
}
