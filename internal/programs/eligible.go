package programs

import (
	"fmt"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Verdict is the eligibility answer for the user's profile.
type Verdict string

const (
	Eligible   Verdict = "yes"
	Ineligible Verdict = "no"
	Unknown    Verdict = "unknown" // never excludes
)

// Person is the part of the profile eligibility needs. Zero fields mean
// "not known" and never exclude.
type Person struct {
	ClassYear int  // 1-7 while a student, 0 = unknown
	Student   bool // currently enrolled (ClassYear is meaningful)
	Postgrad  bool // the current education is a master's or doctorate
	Graduated bool // the latest education ended
	// UnknownDegree: something ended whose degree has a name the app does not know.
	UnknownDegree bool
	GPA           float64 // normalized to a 4.0 scale, 0 = unknown
	Field         string  // field of study of the current/latest education
	Also          *Person // the same person in another study under way (double major)
}

// Eligibility is the verdict with the human-readable reasons behind it.
type Eligibility struct {
	Verdict Verdict  `json:"verdict"`
	Reasons []string `json:"reasons"`
}

// Check decides whether the person may apply. Hard mismatches (class year,
// graduation, GPA) make it "no"; a department mismatch only downgrades to
// "unknown" because department names are too free-form to exclude on.
//
// With several studies under way the one that fits best counts.
func Check(p Program, who Person) Eligibility {
	e := checkOne(p, who)
	rank := map[Verdict]int{Ineligible: 0, Unknown: 1, Eligible: 2}
	for o := who.Also; o != nil; o = o.Also {
		if other := checkOne(p, *o); rank[other.Verdict] > rank[e.Verdict] {
			e = other
		}
	}
	return e
}

func checkOne(p Program, who Person) Eligibility {
	var no, unk []string
	switch {
	case who.Student && who.Postgrad && (len(p.Classes) > 0 || p.NewGradOK):
		unk = append(unk, i18n.L("programs.elig.postgrad")) // class years are those of a bachelor's degree
	case who.Student && who.ClassYear > 0 && len(p.Classes) > 0:
		if !containsInt(p.Classes, who.ClassYear) {
			no = append(no, i18n.L("programs.yearTheProgramIsOpen", who.ClassYear, joinInts(p.Classes)))
		}
	case who.UnknownDegree && (len(p.Classes) > 0 || p.NewGradOK):
		if !p.NewGradOK {
			no = append(no, i18n.L("programs.elig.noGrads"))
		} else {
			unk = append(unk, i18n.L("programs.elig.unknownDegree"))
		}
	case who.Graduated && (len(p.Classes) > 0 || p.NewGradOK):
		if !p.NewGradOK {
			no = append(no, i18n.L("programs.elig.noGrads"))
		}
	case who.Student && who.ClassYear > 0 && p.NewGradOK:
		unk = append(unk, i18n.L("programs.elig.onlyGrads"))
	case len(p.Classes) > 0 || p.NewGradOK:
		unk = append(unk, i18n.L("programs.elig.noClass"))
	}
	if p.MinGPA > 0 {
		switch {
		case who.GPA == 0:
			unk = append(unk, i18n.L("programs.elig.noGPA", p.MinGPA))
		case who.GPA < p.MinGPA:
			no = append(no, i18n.L("programs.elig.lowGPA", who.GPA, p.MinGPA))
		}
	}
	if len(p.Departments) > 0 {
		switch {
		case strings.TrimSpace(who.Field) == "":
			unk = append(unk, i18n.L("programs.elig.noField"))
		case !departmentMatches(p.Departments, who.Field):
			unk = append(unk, i18n.L("programs.elig.fieldMismatch"))
		}
	}
	switch {
	case len(no) > 0:
		return Eligibility{Verdict: Ineligible, Reasons: no}
	case len(unk) > 0:
		return Eligibility{Verdict: Unknown, Reasons: unk}
	case len(p.Classes) == 0 && !p.NewGradOK && p.MinGPA == 0 && len(p.Departments) == 0:
		return Eligibility{Verdict: Unknown, Reasons: []string{i18n.L("programs.elig.unknownRules")}}
	}
	return Eligibility{Verdict: Eligible, Reasons: []string{i18n.L("programs.elig.matches")}}
}

func departmentMatches(depts []string, field string) bool {
	f := textnorm.Key(field)
	for _, d := range depts {
		k := textnorm.Key(d)
		// "Elektrik" matches "Elektrik-Elektronik Mühendisliği" and vice versa.
		if k != "" && (strings.Contains(f, k) || strings.Contains(k, f)) {
			return true
		}
	}
	return false
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func joinInts(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, "-")
}

// PersonFrom derives a Person from the master profile at now. A nil profile
// gives the zero Person (everything unknown).
func PersonFrom(pr *profile.Profile, now time.Time) Person {
	if pr == nil || len(pr.Education) == 0 {
		return Person{}
	}
	var who Person
	studies := profile.Studies(pr, now)
	g, sure, ok := profile.Graduate(pr, now)
	if ok {
		studies = append(studies, g)
	}
	for i := len(studies) - 1; i >= 0; i-- {
		also := who
		who = personIn(studies[i], now)
		if ok && i == len(studies)-1 && who.Graduated && !sure {
			who.Graduated, who.UnknownDegree = false, true
		}
		if i < len(studies)-1 {
			who.Also = &also
		}
	}
	return who
}

func personIn(pr *profile.Profile, now time.Time) Person {
	var who Person
	if cy, ok := profile.ClassYearAt(pr, now); ok {
		who.ClassYear, who.Student = cy, true
	}
	// The entry the class year comes from describes the current standing.
	e, ok := profile.CurrentEducation(pr, now)
	if !ok {
		return who
	}
	who.Field, who.Postgrad = e.Field, profile.IsPostgrad(e.Degree)
	if !who.Student {
		_, known := profile.GraduationYear(pr, now) // not when a higher degree has no dates
		if end, ok := profile.StudyEnd(e.End); ok && known && end.Before(now.AddDate(0, 0, -1)) {
			who.Graduated = true
		}
	}
	if e.GPA > 0 {
		scale := e.GPAScale
		if scale <= 0 {
			scale = 4
		}
		who.GPA = e.GPA / scale * 4
	}
	return who
}
