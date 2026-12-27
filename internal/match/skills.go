package match

import (
	"regexp"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// localSkill is a profile skill or licence and the ways a posting may write it.
type localSkill struct {
	name  string
	forms []skillForm
}

// skillForm is one spelling. A name that is also an everyday word ("Go", "R",
// "Access") is looked for as written, any other by its words in order.
type skillForm struct {
	words []string
	exact string
}

// everydaySkills are everyday words beside those the CV checks know.
var everydaySkills = map[string]bool{"access": true, "teams": true, "notion": true, "slack": true, "linear": true, "sketch": true, "make": true}

// turkishNouns are everyday words of a Turkish posting too; the other
// everyday names are English words, which a Turkish posting has no use for.
var turkishNouns = map[string]bool{"logo": true, "mikro": true}

func newLocalSkill(name string, others ...string) (localSkill, bool) {
	s := localSkill{name: name}
	for _, o := range append([]string{name}, others...) {
		o = strings.TrimSpace(o)
		fold := textnorm.Fold(o)
		if grounding.AmbiguousNames[fold] || grounding.EverydayNames[fold] || everydaySkills[fold] {
			s.forms = append(s.forms, skillForm{exact: fold})
		} else if w := skillWords(o); len(w) > 0 {
			s.forms = append(s.forms, skillForm{words: w})
		}
	}
	return s, len(s.forms) > 0
}

// licenceSkill is a licence. With a class only that class counts: a class B
// driver has no use for a posting that asks for class E.
func licenceSkill(l profile.Licence) (localSkill, bool) {
	if l.Class == "" {
		return newLocalSkill(l.Name, l.NameEN, l.NameTR)
	}
	var forms []string
	names := []string{l.Name, l.NameEN, l.NameTR}
	if f := textnorm.Fold(strings.Join(names, " ")); strings.Contains(f, "surucu") || strings.Contains(f, "ehliyet") || strings.Contains(f, "driv") {
		names = append(names, "ehliyet", "sürücü belgesi", "driving licence", "driving license", "driver's license")
	}
	for _, n := range names {
		if strings.TrimSpace(n) != "" {
			forms = append(forms, l.Class+" sınıfı "+n, l.Class+" "+n, "class "+l.Class+" "+n, n+" "+l.Class, n+" class "+l.Class)
		}
	}
	s, ok := newLocalSkill(forms[0], forms[1:]...)
	s.name = strings.TrimSpace(l.Name)
	return s, ok && s.name != ""
}

func skillWords(s string) []string {
	return strings.Fields(textnorm.Key(symbolReplacer.Replace(strings.ToLower(s))))
}

// skillText is a posting prepared for looking up skills.
type skillText struct {
	orig, fold string
	words      []string
	turkish    bool
}

func newSkillText(s, language string) skillText {
	return skillText{orig: s, fold: textnorm.Fold(s), words: skillWords(s), turkish: language == model.LanguageTR}
}

func (t skillText) mentions(s localSkill) bool { return slices.ContainsFunc(s.forms, t.has) }

func (t skillText) has(f skillForm) bool {
	if f.exact != "" {
		return slices.ContainsFunc(grounding.TermSpans(t.fold, f.exact), func(sp [2]int) bool {
			return !grounding.EverydayUse(t.orig, t.fold, sp) || t.turkish && len(f.exact) > 2 && !turkishNouns[f.exact]
		})
	}
	for i := 0; i+len(f.words) <= len(t.words); i++ {
		if sameWords(f.words, t.words[i:i+len(f.words)]) {
			return true
		}
	}
	return false
}

func sameWords(a, b []string) bool {
	for i := range a {
		if !sameWord(a[i], b[i]) {
			return false
		}
	}
	return true
}

// wordEnding is what may follow the shared part of one word in two forms: a
// plural, a possessive and a case ending ("bakımı", "bakımlarında", "patients").
var wordEnding = regexp.MustCompile(`^(?:e?s|[kg]?(?:l[ae]r)?(?:s?[iu]|[iu][mn]|n[iu]n|[iu][mn][iu]z)?(?:s?[iu]n(?:d[ae]n?|[ae]|[iu])|[dt][ae]n?|y?[ae]|y[iu]|y?l[ae])?(?:k[iu])?)?$`)

// sameWord compares two folded words up to their endings. Unlike stem it does
// not take "excellent" for "Excel".
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	for ; n >= 4; n-- {
		if n < 5 && n < min(len(a), len(b)) {
			break // too little in common, unless it is the whole word
		}
		if wordEnding.MatchString(a[n:]) && wordEnding.MatchString(b[n:]) {
			return true
		}
	}
	return false
}
