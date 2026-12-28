package profile

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"slices"
	"time"
)

// Stage returns the effective career stage: the explicit preference, or
// "student" when an education entry has no end date / ends in the future,
// otherwise "experienced" when there is any full-time/part-time/self-employed
// experience or two years of other work, otherwise "new_grad". The result drives student-only features
// (Programs, class-year/GPA filters, internship answers) and the CV order.
func (p *Profile) Stage(now time.Time) string {
	if p == nil {
		return ""
	}
	if p.Preferences.CareerStage != "" {
		return p.Preferences.CareerStage
	}
	for _, e := range p.Education {
		if studying(e, now) {
			return StageStudent
		}
	}
	for _, x := range p.Experience {
		switch x.Type {
		// An untyped entry is not evidence of paid work (older profiles left
		// internships untyped), so only explicit employment types count.
		case "full_time", "part_time", "self_employed":
			if x.Company != "" {
				return StageExperienced
			}
		}
	}
	if workMonths(p, now) >= 24 {
		return StageExperienced
	}
	return StageNewGrad
}

// workMonths adds up the jobs whose type does not settle the stage: freelance and
// seasonal work, and entries without a type (a CV rarely names one). One of them
// may be an old internship, two years of them are not. A month counts once, and
// only when it is over: two jobs side by side or a contract that runs on add nothing.
func workMonths(p *Profile, now time.Time) int {
	index := func(t time.Time) int { return t.Year()*12 + int(t.Month()) }
	worked := map[int]bool{}
	for _, x := range p.Experience {
		start, ok := parseDate(x.Start)
		if !ok || x.Company == "" || x.Type != "" && x.Type != "freelance" && x.Type != "seasonal" {
			continue
		}
		end := now
		if x.End != "" {
			if end, ok = parseDate(x.End); !ok {
				continue
			}
		}
		for m := index(start); m < min(index(end), index(now)); m++ {
			worked[m] = true
		}
	}
	return len(worked)
}

// StudentMode reports whether student-only features apply.
func (p *Profile) StudentMode(now time.Time) bool {
	s := p.Stage(now)
	return s == StageStudent || s == StageNewGrad
}

// WantedEmployment returns the employment types the user wants, nil for any. A value the app
// does not know, written into the file by hand, says nothing and must exclude nothing.
func (pr Preferences) WantedEmployment() []string {
	if slices.ContainsFunc(pr.EmploymentTypes, func(t string) bool { return !empTypes[t] }) {
		return nil
	}
	return pr.EmploymentTypes
}

// WantedRoles is WantedEmployment for the role categories; the legacy "business" of
// profiles saved before v0.8 is spelled out.
func (pr Preferences) WantedRoles() []string {
	want := roles.ExpandLegacy(pr.RoleCategories)
	if slices.ContainsFunc(want, func(c string) bool { return !roles.Valid(c) }) {
		return nil
	}
	return want
}

// WantedSeniority returns the seniority levels the user wants: the explicit
// list, else a default per career stage. Matching treats a posting whose
// seniority is unknown as wanted ("unknown never excludes").
func (p *Profile) WantedSeniority(now time.Time) []string {
	if p != nil && len(p.Preferences.SeniorityLevels) > 0 {
		if slices.ContainsFunc(p.Preferences.SeniorityLevels, func(l string) bool { return !slices.Contains(contract.SeniorityLevels, l) }) {
			return contract.SeniorityLevels // a word written by hand may mean any of them
		}
		return p.Preferences.SeniorityLevels
	}
	switch p.Stage(now) {
	case StageStudent, StageNewGrad:
		return []string{"intern", "junior"}
	case StageCareerChange:
		return []string{"intern", "junior", "mid"}
	default:
		return contract.SeniorityLevels
	}
}
