package insights

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Scopes of the demand report.
const (
	ScopePrefs = "prefs" // open jobs matching the profile preferences
	ScopeTop   = "top"   // the best ranked jobs (match score)
	ScopeAll   = "all"   // every open, non-hidden job
)

// TrendWeeks is how many weekly buckets the trend covers.
const TrendWeeks = 12

// DefaultTopN is the number of ranked jobs the "top" scope uses.
const DefaultTopN = 50

// SkillStat is one skill's demand.
type SkillStat struct {
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	Count     int      `json:"count"`    // jobs naming it (required or nice)
	Required  int      `json:"required"` // jobs naming it as required
	Nice      int      `json:"nice"`     // jobs naming it only as nice-to-have
	Share     float64  `json:"share"`    // Count / jobs with extracted skills, 0-1
	InProfile bool     `json:"inProfile"`
	FactIDs   []string `json:"factIds"` // profile facts that prove it
	Weekly    []int    `json:"weekly"`  // jobs first seen per week, oldest first (TrendWeeks entries)
	// TrendPP is the change of the skill's share (percentage points) between
	// the previous four weeks and the latest four; TrendKnown is false when
	// either window has no jobs.
	TrendPP    float64 `json:"trendPp"`
	TrendKnown bool    `json:"trendKnown"`
}

// DemandReport is the "Beceriler" tab.
type DemandReport struct {
	Scope      string      `json:"scope"`
	TopN       int         `json:"topN"`
	Jobs       int         `json:"jobs"`       // jobs in scope
	WithSkills int         `json:"withSkills"` // of those, jobs with extracted skills
	Skills     []SkillStat `json:"skills"`
	Weeks      []string    `json:"weeks"`      // Monday of each bucket, YYYY-MM-DD, oldest first
	WeekTotals []int       `json:"weekTotals"` // jobs with skills first seen per week
	HasProfile bool        `json:"hasProfile"`
	// ProfileUnreadable: profile.yaml is damaged, which is not the same as empty.
	ProfileUnreadable bool        `json:"profileUnreadable"`
	Missing           []SkillStat `json:"missing"` // top demanded skills the profile lacks
}

// WeekStart returns the Monday 00:00 of t's week, in t's time zone.
func WeekStart(t time.Time) time.Time {
	d := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day()-d, 0, 0, 0, 0, t.Location())
}

// WeekIndex returns the bucket (0 = oldest of n weeks ending with now's week)
// of t, or -1 when t is outside the window or in the future.
func WeekIndex(t, now time.Time, n int) int {
	if t.IsZero() {
		return -1
	}
	cur := WeekStart(now)
	w := WeekStart(t.In(now.Location()))
	if w.After(cur) {
		return -1
	}
	back := int(cur.Sub(w).Hours()/24+0.5) / 7
	if back >= n {
		return -1
	}
	return n - 1 - back
}

// SelectJobs picks the rows of a scope. Hidden and closed jobs never count.
// prefs may be nil (no preference constraints).
func SelectJobs(rows []store.InsightRow, scope string, prefs *profile.Preferences, topN int) []store.InsightRow {
	var open []store.InsightRow
	for _, r := range rows {
		if r.Closed || r.UserState == string(model.StateHidden) {
			continue
		}
		open = append(open, r)
	}
	switch scope {
	case ScopeTop:
		if topN <= 0 {
			topN = DefaultTopN
		}
		var ranked []store.InsightRow
		for _, r := range open {
			if r.MatchStatus == "ranked" {
				ranked = append(ranked, r)
			}
		}
		sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].MatchScore > ranked[j].MatchScore })
		if len(ranked) > topN {
			ranked = ranked[:topN]
		}
		return ranked
	case ScopePrefs:
		if prefs == nil {
			return open
		}
		var out []store.InsightRow
		for _, r := range open {
			if matchesPrefs(r, *prefs) {
				out = append(out, r)
			}
		}
		return out
	}
	return open
}

// matchesPrefs applies role category, employment type and location. Unknown
// values never exclude (same rule as the hard filters): an empty or "other"
// role category passes. Profiles saved before v0.8 may list the legacy
// "business" category; roles.ExpandLegacy maps it to the office categories.
func matchesPrefs(r store.InsightRow, p profile.Preferences) bool {
	if want := roles.ExpandLegacy(p.RoleCategories); len(want) > 0 && r.RoleCategory != "" && r.RoleCategory != roles.Other && !contains(want, r.RoleCategory) {
		return false
	}
	if len(p.EmploymentTypes) > 0 && r.EmploymentType != "" && r.EmploymentType != string(model.EmploymentUnknown) && !contains(p.EmploymentTypes, r.EmploymentType) {
		return false
	}
	if len(p.Cities) > 0 || p.RemoteOK {
		if r.Remote == string(model.RemoteRemote) {
			return p.RemoteOK || cityIn(p.Cities, r) || r.City == ""
		}
		// "Türkiye Geneli" is no city, except in a posting of another country.
		nationwide := slices.Contains(model.Nationwide, textnorm.Key(r.City)) && (r.Country == "" || r.Country == model.HomeCountryOr(""))
		if len(p.Cities) > 0 && r.City != "" && !nationwide && !cityIn(p.Cities, r) {
			return false
		}
	}
	return true
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func cityIn(cities []string, r store.InsightRow) bool {
	place := " " + textnorm.Key(r.City+" "+r.LocationText) + " "
	for _, c := range cities {
		if cc := contract.WholeCountry(c, ""); cc != "" && (r.Country == cc || r.Country == "") {
			return true
		}
		for _, part := range contract.PartsOf(c) {
			if _, maybe := contract.InPart(part, r.City, r.City+" "+r.LocationText, r.Country); maybe {
				return true
			}
		}
		if slices.ContainsFunc(contract.PlaceKeys(c, ""), func(k string) bool { return strings.Contains(place, " "+k+" ") }) { // as the inbox and the hard filters
			return true
		}
	}
	return false
}

// Demand aggregates the skills of rows. have maps canonical skill keys to the
// profile facts proving them (nil = no profile).
func Demand(rows []store.InsightRow, n *Normalizer, have map[string][]string, now time.Time) DemandReport {
	rep := DemandReport{Jobs: len(rows), HasProfile: have != nil, Skills: []SkillStat{}, Missing: []SkillStat{}}
	cur := WeekStart(now)
	for i := TrendWeeks - 1; i >= 0; i-- {
		rep.Weeks = append(rep.Weeks, cur.AddDate(0, 0, -7*i).Format("2006-01-02"))
	}
	rep.WeekTotals = make([]int, TrendWeeks)

	type acc struct {
		stat    SkillStat
		spelled map[string]int
	}
	stats := map[string]*acc{}
	for _, r := range rows {
		seen := map[string]bool{}  // key -> already counted for this job
		isReq := map[string]bool{} // key -> named as required
		var order []string
		visit := func(list []string, required bool) {
			for _, raw := range list {
				for _, c := range n.Canon(raw) {
					a := stats[c.Key]
					if a == nil {
						a = &acc{stat: SkillStat{Key: c.Key, Name: c.Display, Weekly: make([]int, TrendWeeks)}, spelled: map[string]int{}}
						stats[c.Key] = a
					}
					a.spelled[c.Display]++
					if !seen[c.Key] {
						seen[c.Key] = true
						order = append(order, c.Key)
					}
					if required {
						isReq[c.Key] = true
					}
				}
			}
		}
		visit(r.SkillsRequired, true)
		visit(r.SkillsNice, false)
		if len(order) == 0 {
			continue
		}
		rep.WithSkills++
		wi := WeekIndex(model.ParseTime(r.FirstSeenAt), now, TrendWeeks)
		if wi >= 0 {
			rep.WeekTotals[wi]++
		}
		for _, k := range order {
			a := stats[k]
			a.stat.Count++
			if isReq[k] {
				a.stat.Required++
			} else {
				a.stat.Nice++
			}
			if wi >= 0 {
				a.stat.Weekly[wi]++
			}
		}
	}

	for k, a := range stats {
		s := a.stat
		if !knownDisplay(n, k) {
			s.Name = bestSpelling(a.spelled)
		}
		if rep.WithSkills > 0 {
			s.Share = float64(s.Count) / float64(rep.WithSkills)
		}
		if ids, ok := have[k]; ok {
			s.InProfile, s.FactIDs = true, ids
		}
		s.TrendPP, s.TrendKnown = trend(s.Weekly, rep.WeekTotals)
		rep.Skills = append(rep.Skills, s)
	}
	sort.Slice(rep.Skills, func(i, j int) bool {
		a, b := rep.Skills[i], rep.Skills[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Required != b.Required {
			return a.Required > b.Required
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if have != nil {
		for _, s := range rep.Skills {
			if !s.InProfile && len(rep.Missing) < 12 {
				rep.Missing = append(rep.Missing, s)
			}
		}
	}
	return rep
}

func knownDisplay(n *Normalizer, key string) bool {
	_, ok := n.display[key]
	return ok
}

// bestSpelling picks the most frequent raw spelling (shorter wins ties).
func bestSpelling(m map[string]int) string {
	best, bn := "", -1
	for s, c := range m {
		if c > bn || (c == bn && (len(s) < len(best) || (len(s) == len(best) && s < best))) {
			best, bn = s, c
		}
	}
	return best
}

// trend compares the skill's share over the latest 4 weeks with the 4 before.
func trend(weekly, totals []int) (pp float64, known bool) {
	n := len(weekly)
	if n < 8 {
		return 0, false
	}
	sum := func(a []int, from, to int) int {
		t := 0
		for _, v := range a[from:to] {
			t += v
		}
		return t
	}
	rt, pt := sum(totals, n-4, n), sum(totals, n-8, n-4)
	if rt == 0 || pt == 0 {
		return 0, false
	}
	rs := float64(sum(weekly, n-4, n)) / float64(rt)
	ps := float64(sum(weekly, n-8, n-4)) / float64(pt)
	return (rs - ps) * 100, true
}
