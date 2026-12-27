package match

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Points of the approximate fit. They add up to 90, not 100: an estimate that
// has not read the requirements must not claim a full match.
const (
	localFieldPoints = 30 // the posting is in the field of a target role
	localTitlePoints = 30 // its title names a target role
	localSkillPoints = 30 // it mentions skills of the profile
	localSkillsFull  = 3  // this many mentioned skills earn all skill points
)

// LocalFit estimates, without any provider, how well a posting fits the
// profile (0-90) and names the profile skills the posting mentions. Unlike
// the BM25 prefilter score, which only orders the jobs of one run, it depends
// on nothing but the profile and the posting, so it can be shown and compared.
func LocalFit(p *profile.Profile, j model.Job) (score int, skills []string) {
	return newLocalFitter(p).fit(j)
}

// localFitter holds what LocalFit reads from the profile, for many postings.
type localFitter struct {
	fields map[string]bool
	titles [][]string
	skills []localSkill
}

type localSkill struct {
	name  string
	forms [][]string // tokens of the name and of every alias
}

func newLocalFitter(p *profile.Profile) *localFitter {
	f := &localFitter{fields: map[string]bool{}}
	wanted := p.Preferences.TargetRoles
	if len(wanted) == 0 { // nothing stated: more of what the user did so far
		for _, e := range p.Experience {
			wanted = append(wanted[:len(wanted):len(wanted)], e.Role)
		}
	}
	for _, r := range wanted {
		if c := roles.FromTitle(r, ""); c != roles.Other {
			f.fields[c] = true
		}
		if t := Tokens(r); len(t) > 0 {
			f.titles = append(f.titles, t)
		}
	}
	add := func(name string, others ...string) {
		s := localSkill{name: name}
		for _, form := range append([]string{name}, others...) {
			if t := Tokens(form); len(t) > 0 {
				s.forms = append(s.forms, t)
			}
		}
		if len(s.forms) > 0 {
			f.skills = append(f.skills, s)
		}
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			add(s.Name, append([]string{s.NameEN, s.NameTR}, s.Aliases...)...)
		}
	}
	for _, l := range p.Licences {
		add(l.Name, l.NameEN)
	}
	return f
}

func (f *localFitter) fit(j model.Job) (int, []string) {
	score := 0
	if f.fields[j.RoleCategory] {
		score += localFieldPoints
	}
	title := tokenSet(j.Title)
	best := 0.0
	for _, t := range f.titles {
		n := 0
		for _, w := range t {
			if title[w] {
				n++
			}
		}
		best = max(best, float64(n)/float64(len(t)))
	}
	score += int(best*localTitlePoints + 0.5)

	text := tokenSet(strings.Join([]string{j.Title, j.Summary, strings.Join(j.SkillsRequired, " "), strings.Join(j.SkillsNice, " "), contract.Clip(j.DescriptionText, 6000)}, " "))
	found := []string{}
	for _, s := range f.skills {
		if slices.ContainsFunc(s.forms, func(form []string) bool {
			return !slices.ContainsFunc(form, func(w string) bool { return !text[w] })
		}) && !slices.Contains(found, s.name) {
			found = append(found, s.name)
		}
	}
	return score + min(len(found), localSkillsFull)*localSkillPoints/localSkillsFull, found
}

func tokenSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range Tokens(s) {
		m[w] = true
	}
	return m
}

// LocalMatch is an unscored job with its approximate fit.
type LocalMatch struct {
	Job    model.Job
	Score  int
	Skills []string
}

// localMatches returns the rows at or above threshold, best first.
func localMatches(p *profile.Profile, rows []store.MatchRow, threshold int) []LocalMatch {
	f := newLocalFitter(p)
	out := []LocalMatch{}
	for _, r := range rows {
		if s, skills := f.fit(r.Job); s >= threshold {
			out = append(out, LocalMatch{Job: r.Job, Score: s, Skills: skills})
		}
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].Score > out[k].Score })
	return out
}

// Unscored looks at the open, untriaged jobs without a provider score: how many
// there are, how many of the newest pass the hard filters, and which of those
// reach threshold by their approximate fit. It never calls a provider.
func Unscored(ctx context.Context, st *store.Store, prof *profile.Profile, threshold int, now time.Time) (total, eligible int, local []LocalMatch, err error) {
	total, rows, err := unscoredRows(ctx, st, prof, now)
	if err != nil || len(rows) == 0 {
		return total, 0, []LocalMatch{}, err
	}
	return total, len(rows), localMatches(prof, rows, threshold), nil
}
