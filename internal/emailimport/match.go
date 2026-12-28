package emailimport

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// This file is the response-matching engine: given a classified response
// (ClassifyResponse) and the tracked jobs, it decides which job the mail is
// about. It is pure — no store, no UI — so the service layer only feeds it
// the targets and applies the outcome.

func compactKey(s string) string {
	return strings.ReplaceAll(textnorm.Key(s), " ", "")
}

// TargetsFor leaves out jobs applied to after m was sent: an old rejection does
// not answer a new application. A day of slack covers late marking.
func TargetsFor(m Message, targets []model.ResponseTarget) []model.ResponseTarget {
	if m.Date.IsZero() {
		return targets
	}
	out := make([]model.ResponseTarget, 0, len(targets))
	for _, t := range targets {
		if at := model.ParseTime(t.AppliedAt); at.IsZero() || !m.Date.Before(at.Add(-24*time.Hour)) {
			out = append(out, t)
		}
	}
	return out
}

// MatchResponseTarget finds the job a response is about. It requires a
// normalized company match (name, slug or web/email domain), never a fuzzy one,
// and returns ambiguous=true when more than one job fits. The jobs that already
// have their answer take part, so a mail about one of them does not move
// another; one is returned only when the mail names its title.
func MatchResponseTarget(resp Response, m Message, targets []model.ResponseTarget) (model.ResponseTarget, bool, bool) {
	hints, matched := employerTargets(resp, m, targets)
	// Together: "Nurse - Leeds" at the longer name goes before "Nurse" at the shorter.
	named := titledTargets(resp, append(slices.Clone(matched), longerNames(hints, matched, targets)...))
	if here := slices.DeleteFunc(slices.Clone(named), func(t model.ResponseTarget) bool { return !slices.Contains(matched, t) }); len(here) > 0 {
		named = here
	}
	if len(named) == 1 {
		return named[0], true, false // open or not: the log shows the job
	}
	if len(named) > 1 {
		// The mail fits more than one title (a base form such as "Cook" fits
		// "Cook (York)" and "Cook (Leeds)"). Only a word-for-word title in
		// the mail picks a clear winner; which of them is still open does
		// not resolve the ambiguity — the mail may answer the closed one.
		if title := textnorm.Key(strings.TrimSpace(resp.Title)); title != "" {
			var exact []model.ResponseTarget
			for _, t := range named {
				if textnorm.Key(t.Title) == title {
					exact = append(exact, t)
				}
			}
			if len(exact) == 1 {
				return exact[0], true, false
			}
		}
		return model.ResponseTarget{}, false, true
	}
	matched = slices.DeleteFunc(matched, func(t model.ResponseTarget) bool { return !OpenTarget(t) })
	if len(matched) == 0 {
		return model.ResponseTarget{}, false, false
	}
	if len(matched) > 1 && strings.TrimSpace(resp.Title) != "" {
		var narrowed []model.ResponseTarget
		for _, t := range matched {
			if TitleFits(resp.Title, t.Title) {
				narrowed = append(narrowed, t)
			}
		}
		if len(narrowed) == 1 {
			return narrowed[0], true, false
		}
	}
	if len(matched) > 1 {
		return model.ResponseTarget{}, false, true
	}
	if otherWork(resp, matched[0]) {
		return model.ResponseTarget{}, false, false
	}
	if namesUnrelatedTitle(resp, matched[0]) {
		return model.ResponseTarget{}, false, false
	}
	return matched[0], true, false
}

// EmployerTargets returns the jobs of the employer that m can be about: open ones,
// and those closed since it was sent. An application closed last year has nothing
// to do with it. A rejection letter often follows weeks after the user heard the
// answer by phone, so for one the jobs closed lately count too.
func EmployerTargets(resp Response, m Message, targets []model.ResponseTarget) []model.ResponseTarget {
	_, matched := employerTargets(resp, m, targets)
	late := 24 * time.Hour
	if resp.Kind == ResponseRejected {
		late = 90 * 24 * time.Hour
	}
	return slices.DeleteFunc(slices.Clone(matched), func(t model.ResponseTarget) bool {
		at, late := model.ParseTime(t.ChangedAt), late
		if t.Answered { // its letter is here already
			late = 24 * time.Hour
		}
		return !OpenTarget(t) && !m.Date.IsZero() && !at.IsZero() && at.Before(m.Date.Add(-late))
	})
}

func employerTargets(resp Response, m Message, targets []model.ResponseTarget) (hints []string, matched []model.ResponseTarget) {
	hints = append([]string(nil), resp.CompanyHints...)
	if resp.Company != "" {
		hints = append(hints, resp.Company)
	}
	senderHost := hostOf(m.FromDomain())
	senderBase := Registrable(senderHost)
	label, _, _ := strings.Cut(senderBase, ".")
	if senderHost == "" || HostUnder(senderHost, JobBoardDomains) {
		// "Kariyer.net" as the sender is the platform, not the employer.
		hints = slices.DeleteFunc(hints, func(h string) bool {
			k := compactKey(h)
			return k != "" && (k == compactKey(label) || k == compactKey(senderBase))
		})
		senderHost, senderBase, label = "", "", ""
	}
	if label != "" && hasWords(m.FromName+" "+resp.Text, label) {
		label = "" // the mail itself says the name too
	}

	matched = companyTargets(hints, label, senderHost, senderBase, targets, false)
	if len(matched) == 0 {
		matched = companyTargets(resp.Mentioned, "", "", "", targets, true)
	}
	return hints, matched
}

// namesUnrelatedTitle reports whether the mail names a position that is plainly
// not the target's: the named title neither fits the target's title (also in
// its base form) nor shares a meaningful word with it, and both are written in
// the same language, so this is not a translated name either. The mail answers
// an application that is not in the list (EM-142); assigning it here would move
// another application of the same employer, often in the same field of work.
// Different languages keep the old behaviour: the mail may name the same job in
// the other language, which the word overlap cannot see.
func namesUnrelatedTitle(resp Response, t model.ResponseTarget) bool {
	named := strings.TrimSpace(resp.Title)
	if named == "" {
		return false
	}
	// A generic wording ("the full time role") is no evidence about which
	// position the mail means; the rule needs a word that names a job.
	meaningful := false
	for _, w := range strings.Fields(textnorm.Key(named)) {
		if len([]rune(w)) >= 3 && !titleStopWords[w] {
			meaningful = true
			break
		}
	}
	if !meaningful {
		return false
	}
	if TitleFits(named, t.Title) || TitleFits(named, BaseTitle(t.Title)) {
		return false
	}
	if meaningfulOverlap(named, t.Title) {
		return false
	}
	return likelyTurkish(named) == likelyTurkish(t.Title)
}

// titleStopWords are words that say a level or a generic kind of position, not
// which position it is: their overlap does not make two titles the same job.
var titleStopWords = map[string]bool{
	"senior": true, "junior": true, "lead": true, "head": true, "chief": true,
	"kidemli": true, "bas": true,
	"manager": true, "mudur": true, "muduru": true, "sorumlu": true, "sorumlusu": true,
	"sef": true, "sefi": true,
	"uzman": true, "uzmani": true, "specialist": true, "consultant": true, "danisman": true, "danismani": true,
	"asistan": true, "asistani": true, "assistant": true,
	"eleman": true, "elemani": true, "clerk": true, "officer": true,
	"koordinator": true, "coordinator": true,
	"temsilci": true, "temsilcisi": true, "representative": true, "advisor": true,
	"personel": true, "personeli": true, "staff": true,
	"intern": true, "stajyer": true, "trainee": true, "associate": true,
	"full": true, "part": true, "time": true, "tam": true, "yari": true, "zamanli": true,
	"uzaktan": true, "remote": true, "hybrid": true, "hibrit": true,
	"ve": true, "of": true, "the": true, "and": true, "for": true, "de": true, "da": true,
	"role": true, "position": true, "job": true, "opening": true, "internship": true,
	"pozisyon": true, "pozisyonu": true, "ilan": true, "ilani": true, "rol": true, "rolu": true,
}

// meaningfulOverlap reports whether two titles share a word that says which
// position it is, not just a level or a generic kind ("Hemşire" in "Klinik
// Hemşiresi" and "Hemşire"; not "Uzmanı" in every second Turkish title).
func meaningfulOverlap(a, b string) bool {
	wb := strings.Fields(textnorm.Key(b))
	for _, w := range strings.Fields(textnorm.Key(a)) {
		if len([]rune(w)) < 3 || titleStopWords[w] {
			continue
		}
		if slices.Contains(wb, w) {
			return true
		}
	}
	return false
}

// turkishTitleWords are words that mark a title as Turkish; the check runs on
// whole words after folding, so "asistan" does not mark the English
// "assistant".
var turkishTitleWords = map[string]bool{
	"hemsire": true, "hemsiresi": true, "asci": true, "ascibasi": true, "garson": true,
	"kasiyer": true, "sofor": true, "kaynakci": true, "elektrikci": true,
	"teknisyen": true, "teknisyeni": true, "ogretmen": true, "ogretmeni": true,
	"muhasebe": true, "finans": true, "satis": true, "musteri": true,
	"depo": true, "lojistik": true, "sehir": true,
	"danismani": true, "danisman": true, "uzmani": true, "uzman": true,
	"muduru": true, "mudur": true, "elemani": true, "eleman": true,
	"analisti": true, "analist": true, "asistani": true, "asistan": true,
	"sorumlusu": true, "sorumlu": true, "yardimcisi": true, "yardimci": true,
	"muhendisi": true, "muhendis": true, "gelistirici": true,
	"bakicisi": true, "bakici": true, "sefi": true,
	"isi": true, "pozisyonu": true, "ilani": true,
}

// likelyTurkish reports whether a title looks Turkish rather than English,
// by its letters or its whole words. It decides only whether a named title
// may be the same job written in the other language.
func likelyTurkish(s string) bool {
	for _, r := range s {
		if strings.ContainsRune("çğıİöşüÇĞİÖŞÜ", r) {
			return true
		}
	}
	for _, w := range strings.Fields(textnorm.Fold(s)) {
		if turkishTitleWords[w] {
			return true
		}
	}
	return false
}

// titledTargets returns the targets whose title stands in the mail.
func titledTargets(resp Response, targets []model.ResponseTarget) []model.ResponseTarget {
	titles := make([]string, len(targets))
	for i, t := range targets {
		titles[i] = t.Title
	}
	names := calledIn(resp.Text, resp.Title, titles)
	in := titlesIn(resp.Text, names, true)
	var out []model.ResponseTarget
	for i, t := range targets {
		if in[textnorm.Key(names[i])] {
			out = append(out, t)
		}
	}
	return out
}

// longerNames returns the targets at an employer whose name goes on after the one
// the mail gives: jobs at "Acme" matched, but the one it names may be found at
// "Acme Teknoloji". A mail of "Acme Foods" names neither.
func longerNames(hints []string, matched, targets []model.ResponseTarget) []model.ResponseTarget {
	if len(matched) == 0 {
		return nil
	}
	name := quality.CompanyName(matched[0].Company)
	if len([]rune(name)) < 3 || slices.ContainsFunc(matched, func(t model.ResponseTarget) bool {
		return quality.CompanyName(t.Company) != name
	}) || slices.ContainsFunc(hints, func(h string) bool {
		h, _, _ = strings.Cut(h, ". ") // it may run into the next sentence
		return strings.HasPrefix(quality.CompanyName(h), name+" ")
	}) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(targets), func(t model.ResponseTarget) bool {
		return !strings.HasPrefix(quality.CompanyName(t.Company), name+" ")
	})
}

// OpenTarget: only a job in applied or interview can be advanced.
func OpenTarget(t model.ResponseTarget) bool {
	return model.UserState(t.State).IsOpen()
}

var (
	reWord = regexp.MustCompile(`[\pL\pN\pM]+`)
	// reInSentence: a title inside a sentence has a common word next to it ("the
	// Nurse position", "applied for Nurse") or a label ("Position: Nurse").
	reInSentenceTo   = regexp.MustCompile(`(?:\p{Ll}[ \t\x{a0}]+|:[ \t\x{a0}]*)["'“‘(*]*$`)
	reTitleExtra     = regexp.MustCompile(`\s*[(\[|,]|\s[-–—]\s`)
	reNextSentence   = regexp.MustCompile(`\.\s+\p{Lu}`)
	reInSentenceFrom = regexp.MustCompile(`^["'”’)*]*\s+\p{Ll}[\p{Ll}'’]*(?:[.,]?\s|$)`)
)

// titlesIn returns the keys of the titles that stand in the text. "Nurse Manager"
// does not name the job "Nurse". inSentence: the text is a mail, whose first line
// is the subject, and "HR Manager" below a name is the writer's own title.
func titlesIn(text string, titles []string, inSentence bool) map[string]bool {
	var keys []string
	for _, t := range titles {
		if k := textnorm.Key(t); k != "" {
			keys = append(keys, k)
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int { return len(b) - len(a) })
	locs := reWord.FindAllStringIndex(text, -1)
	words := make([]string, len(locs))
	for i, l := range locs {
		words[i] = textnorm.Key(text[l[0]:l[1]])
	}
	// The text is the subject, then ResponseTextSep, then the body (a text
	// built by hand may lack the separator): the subject is the first line.
	subject := strings.Index(text, ResponseTextSep)
	if subject < 0 {
		subject = strings.IndexByte(text, '\n')
	} else {
		subject += len(ResponseTextSep) - 1 // the separator's newline
	}
	in := map[string]bool{}
	for _, k := range keys {
		w := strings.Fields(k)
		for i := 0; i+len(w) <= len(words); i++ {
			if !slices.Equal(words[i:i+len(w)], w) {
				continue
			}
			from, to := locs[i][0], locs[i+len(w)-1][1]
			if !inSentence || from < subject || reInSentenceTo.MatchString(text[max(0, from-20):from]) || reInSentenceFrom.MatchString(text[to:]) {
				in[k] = true
			}
			clear(words[i : i+len(w)]) // the words of one title are not another one
		}
	}
	return in
}

// calledIn returns the titles as the mail would write them: "Senior Nurse" for
// "Senior Nurse (Leeds)", which is not in the text but is named without its end.
// Else only the job "Nurse" would be found in "the Senior Nurse position".
func calledIn(text, named string, titles []string) []string {
	out := slices.Clone(titles)
	// Named with every word but such an end: then "Nurse" is not "Nurse Manager".
	whole := slices.ContainsFunc(titles, func(t string) bool { return textnorm.Key(BaseTitle(t)) == textnorm.Key(named) })
	for i, t := range titles {
		if hasWords(text, t) {
			continue
		}
		short := BaseTitle(t)
		if short == t || !hasWords(named, short) {
			if short = named; whole || !strings.HasPrefix(textnorm.Key(t), textnorm.Key(named)+" ") {
				continue
			}
		}
		// "Nurse - Leeds" in the mail is not "Nurse - York".
		if textnorm.Key(short) != "" && !slices.ContainsFunc(titles, func(o string) bool { return hasWords(o, short) && hasWords(text, o) }) {
			out[i] = short
		}
	}
	return out
}

// BaseTitle cuts the place, contract or code at the end of a title. "Acme - Nurse"
// begins with something else and stays.
func BaseTitle(title string) string {
	if loc := reTitleExtra.FindStringIndex(title); loc != nil && loc[0] > 0 && roles.FromTitle(title[:loc[0]], "") == roles.FromTitle(title, "") {
		return title[:loc[0]]
	}
	return title
}

// NamesOther reports whether the title a mail names is that of another job of
// the employer, not of the target.
func NamesOther(named, target string, others []string) bool {
	// "Nurse" may well be the target "Nurse (Leeds)".
	base := textnorm.Key(BaseTitle(target))
	others = slices.DeleteFunc(slices.Clone(others), func(o string) bool { return textnorm.Key(o) == base })
	target = calledIn(named, named, append([]string{target}, others...))[0]
	for i, o := range others {
		if b := BaseTitle(o); hasWords(named, b) {
			others[i] = b
		}
	}
	if in := titlesIn(named, append([]string{target}, others...), false); len(in) > 0 {
		return !in[textnorm.Key(target)]
	}
	return !hasWords(target, named) && !TitleFits(named, target) &&
		slices.ContainsFunc(others, func(t string) bool { return TitleFits(named, t) })
}

// otherWork reports whether the title a mail names is plainly another job than
// t: no word in common and another field of work ("Nurse", "Cook"). The mail is
// about an application that was never entered. "Cook" and "Aşçı" are one field.
func otherWork(resp Response, t model.ResponseTarget) bool {
	if reNextSentence.MatchString(resp.Title) {
		return false // it ran into the next sentence
	}
	n := textnorm.Key(resp.Title)
	names := append([]string{t.Company}, resp.CompanyHints...)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for _, c := range names {
		if _, after, ok := strings.Cut(" "+n+" ", " "+textnorm.Key(c)+" "); ok && textnorm.Key(c) != "" {
			n = strings.TrimSpace(after) // "Globex firmasına Hemşire pozisyonu için"
		}
	}
	words := strings.Fields(textnorm.Key(t.Title))
	if n == "" || slices.ContainsFunc(strings.Fields(n), func(w string) bool { return slices.Contains(words, w) }) {
		return false
	}
	a, b := roles.FromTitle(n, ""), roles.FromTitle(t.Title, "")
	return a != b && a != roles.Other && b != roles.Other && !(sells(a, n) && sells(b, t.Title))
}

// sells: a "Satış Danışmanı" (retail) or "Müşteri Temsilcisi" (customer service)
// is a "Sales Advisor" in the English mail of the same shop.
func sells(role, title string) bool {
	return role == roles.SalesMarket || role == roles.CustomerSvc || strings.Contains(textnorm.Fold(title), "satis")
}

// TitleFits reports whether the title a mail names is the title of a job, or one
// begins with the other.
func TitleFits(named, title string) bool {
	tk, jk := textnorm.Key(named), textnorm.Key(title)
	return tk != "" && jk != "" && (jk == tk || strings.HasPrefix(jk, tk+" ") || strings.HasPrefix(tk, jk+" "))
}

func hasWords(title, named string) bool {
	return strings.Contains(" "+textnorm.Key(title)+" ", " "+textnorm.Key(named)+" ")
}

// companyTargets returns the jobs whose company one of the names or the sender's
// domain gives, the best matches only: a mail of "Acme Foods" is about the job
// there, not about the one at "Acme". label is a name known from the sender's
// address alone, which may be that of the parent company. whole: a name must hold
// the whole company name, "Leeds" is not "Leeds City Council".
func companyTargets(names []string, label, senderHost, senderBase string, targets []model.ResponseTarget, whole bool) []model.ResponseTarget {
	var hintKeys []string
	for _, h := range names {
		if k := textnorm.Key(h); len([]rune(k)) >= 2 && !slices.Contains(hintKeys, k) {
			hintKeys = append(hintKeys, k)
		}
	}
	hintNames := make([]string, len(hintKeys)) // "Acme A.Ş." and "Acme" are one employer
	for i, k := range hintKeys {
		hintNames[i] = quality.CompanyName(k)
	}
	var matched []model.ResponseTarget
	best := 0
	seenJob := map[int64]bool{}
	for _, t := range targets {
		if seenJob[t.JobID] {
			continue
		}
		companyKey := quality.CompanyName(t.Company)
		slugKey := textnorm.Key(t.CompanySlug)
		slugCompact := compactKey(t.CompanySlug)
		companyCompact := compactKey(t.Company)
		// Twice the number of words in common, one more for the whole name.
		score := 0
		for i, hk := range hintKeys {
			hCompact, n := strings.ReplaceAll(hk, " ", ""), 0
			hk := hintNames[i]
			switch {
			case hk == companyKey || hintKeys[i] == slugKey,
				hCompact != "" && (hCompact == slugCompact || hCompact == companyCompact):
				n = 2*len(strings.Fields(companyKey)) + 1
			case len([]rune(hk)) >= 3 && companyKey != "" &&
				(!whole && strings.HasPrefix(companyKey, hk+" ") || strings.HasPrefix(hk, companyKey+" ")):
				// Word-boundary shorter name ("acme" vs "acme teknoloji"); not
				// a substring/Levenshtein match.
				n = 2 * min(len(strings.Fields(hk)), len(strings.Fields(companyKey)))
			}
			if n > 0 && label != "" && hCompact == compactKey(label) {
				n = 1
			}
			score = max(score, n)
		}
		if score == 0 && senderBase != "" {
			for _, raw := range []string{t.Website, t.URL} {
				h := hostOf(raw)
				if h == "" || HostUnder(h, JobBoardDomains) {
					continue
				}
				if senderHost == h || senderBase == Registrable(h) && !HostUnder(h, SharedATSHosts) {
					score = 1
					break
				}
			}
		}
		if score == 0 || score < best {
			continue
		}
		if score > best {
			matched, best = nil, score
		}
		seenJob[t.JobID] = true
		matched = append(matched, t)
	}
	return matched
}
