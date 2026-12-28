package apply

import (
	"slices"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// Keyword statuses.
const (
	KWShown   = "shown"   // in the profile and visible on the CV
	KWHidden  = "hidden"  // in the profile but not on this CV: consider emphasising
	KWMissing = "missing" // not in the profile: an honest gap
)

// Keyword is one skill the posting asks for.
type Keyword struct {
	Term     string   `json:"term"`
	Required bool     `json:"required"` // false = nice to have
	Status   string   `json:"status"`
	FactIDs  []string `json:"factIds"` // profile facts that show it (for "hidden")
}

// Keywords compares the posting's required and nice skills with the profile
// and with the text that is actually on the CV. A keyword counts as present
// when the profile names it (or an alias) as a skill or in a bullet's tech
// list, or the fact text mentions it. Absent ones are reported as honest gaps:
// nothing here ever adds them to the CV.
func Keywords(p *profile.Profile, j model.Job, cvText string) []Keyword {
	p = profile.Grounds(p) // a tool the strengthening only asked about is no skill
	lx := NewLexicon(p)
	profHay := newHay(append(factTextList(p), skillNames(p)...))
	cvHay := newHay([]string{cvText})
	texts := factTexts(p)
	named := map[string]bool{} // skills written in lower case
	for _, n := range append(skillNames(p), techNames(p)...) {
		for _, w := range grounding.Tokenize(n) {
			if w.Text == strings.ToLower(w.Text) {
				named[textnorm.Fold(w.Text)] = true
			}
		}
	}
	// "English" for İngilizce and "B sınıfı ehliyet" for a licence of class B are no gaps.
	// Only languages, at the level asked for, and licences are looked up by Insights: its
	// groups join what is one skill for a count ("SAP FI", "SAP MM"), not for a claim.
	norm := insights.NewNormalizer(insights.ProfileGroups(p)...)
	skills := insights.ProfileSkills(p, norm)
	known := func(term string) (ids []string, shown, ok bool) {
		canon, need := norm.Canon(term), match.LevelAsked(term)
		shown = true
		for _, c := range canon {
			names, proved := norm.Names(c.Key), false
			for _, id := range skills[c.Key] {
				for _, l := range p.Languages {
					if l.ID == id && profile.LanguageRank(l.Level) >= need {
						ids, proved = append(ids, id), true
					}
				}
				for _, l := range p.Licences {
					if l.ID == id {
						ids, proved = append(ids, id), true
						names = append(names, l.Name, l.NameEN, l.NameTR)
					}
				}
			}
			if !proved {
				return nil, false, false
			}
			shown = shown && slices.ContainsFunc(names, func(s string) bool { return containsWords(cvHay.folded, textnorm.Fold(s)) })
		}
		slices.Sort(ids)
		return slices.Compact(ids), shown, len(canon) > 0
	}
	var out []Keyword
	seen := map[string]bool{}
	add := func(term string, required bool) {
		term = strings.TrimSpace(term)
		key := textnorm.Fold(term)
		if term == "" || seen[key] {
			return
		}
		seen[key] = true
		k := Keyword{Term: term, Required: required, Status: KWMissing, FactIDs: []string{}}
		remark := insights.Remark(term) // "Python (Django, Flask)" asks for these too
		if plain := textnorm.Fold(insights.Plain(term)); !remark && plain != "" && !slices.ContainsFunc(norm.Canon(term), func(c insights.Canon) bool { return norm.Language(c.Key) }) {
			key = plain // "İleri düzey Excel"; the level of a language counts, see known
		}
		group := lx.groupOf(key)
		// "Go" and "Spring" are also everyday words: only the capitalised name
		// counts, unless the profile itself lists the skill in lower case.
		words := func(h *hay) bool {
			return (!grounding.AmbiguousNames[key] || named[key]) && containsWords(h.folded, key)
		}
		inProfile := hasTechGroup(lx, profHay, group) || words(profHay)
		if inProfile {
			k.Status = KWHidden
			if hasTechGroup(lx, cvHay, group) || words(cvHay) {
				k.Status = KWShown
			}
			for id, t := range texts {
				ft := newHay([]string{t})
				if hasTechGroup(lx, ft, group) || words(ft) {
					k.FactIDs = append(k.FactIDs, id)
				}
			}
			sort.Strings(k.FactIDs)
		} else if ids, shown, ok := known(term); ok && !remark {
			k.Status, k.FactIDs = KWHidden, ids
			if shown {
				k.Status = KWShown
			}
		}
		out = append(out, k)
	}
	for _, s := range j.SkillsRequired {
		add(s, true)
	}
	for _, s := range j.SkillsNice {
		add(s, false)
	}
	return out
}

// techNames are the technologies listed next to bullets and projects.
func techNames(p *profile.Profile) []string {
	var out []string
	for _, e := range p.Experience {
		for _, b := range e.Bullets {
			out = append(out, b.Tech...)
		}
	}
	for _, pr := range p.Projects {
		out = append(out, pr.Tech...)
		for _, b := range pr.Bullets {
			out = append(out, b.Tech...)
		}
	}
	return out
}

func containsWords(folded, term string) bool {
	return term != "" && len(grounding.TermSpans(folded, term)) > 0
}

func factTextList(p *profile.Profile) []string {
	var out []string
	for _, f := range profile.Facts(p) {
		out = append(out, f.Text)
	}
	return out
}

func skillNames(p *profile.Profile) []string {
	var out []string
	for _, g := range p.Skills {
		for _, s := range g.Items {
			out = append(out, s.Name)
			out = append(out, s.Aliases...)
		}
	}
	for _, l := range p.Licences {
		out = append(out, l.Name, l.NameEN, l.NameTR)
	}
	return out
}

// CVText flattens the template data to the plain text of the CV, in the
// order the template prints it.
func CVText(cv typst.CV) string {
	var sb strings.Builder
	sb.WriteString(cv.Name + "\n")
	for _, c := range cv.Contact {
		sb.WriteString(c.Text + "\n")
	}
	if cv.Summary != "" {
		sb.WriteString(cv.Summary + "\n")
	}
	for _, s := range cv.Sections {
		sb.WriteString(s.Heading + "\n")
		for _, e := range s.Entries {
			sb.WriteString(e.Title + " " + e.Subtitle + " " + e.Dates + " " + e.Meta + "\n")
			for _, b := range e.Bullets {
				sb.WriteString(b + "\n")
			}
		}
		for _, l := range s.Lines {
			sb.WriteString(l.Label + " " + l.Text + "\n")
		}
		if s.Text != "" {
			sb.WriteString(s.Text + "\n")
		}
	}
	return sb.String()
}
