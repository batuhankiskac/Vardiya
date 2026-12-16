package programs

import (
	"fmt"
	"strings"
	"time"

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
	ClassYear int     // 1-7 while a student, 0 = unknown
	Student   bool    // currently enrolled (ClassYear is meaningful)
	Graduated bool    // the latest education ended
	GPA       float64 // normalized to a 4.0 scale, 0 = unknown
	Field     string  // field of study of the current/latest education
}

// Eligibility is the verdict with the human-readable reasons behind it.
type Eligibility struct {
	Verdict Verdict  `json:"verdict"`
	Reasons []string `json:"reasons"`
}

// Check decides whether the person may apply. Hard mismatches (class year,
// graduation, GPA) make it "no"; a department mismatch only downgrades to
// "unknown" because department names are too free-form to exclude on.
func Check(p Program, who Person) Eligibility {
	var no, unk []string
	switch {
	case who.Student && who.ClassYear > 0 && len(p.Classes) > 0:
		if !containsInt(p.Classes, who.ClassYear) {
			no = append(no, fmt.Sprintf("%d. sınıf: program %s sınıf öğrencilerine açık", who.ClassYear, joinInts(p.Classes)))
		}
	case who.Graduated && (len(p.Classes) > 0 || p.NewGradOK):
		if !p.NewGradOK {
			no = append(no, "program mezunlara açık değil")
		}
	case len(p.Classes) > 0 || p.NewGradOK:
		unk = append(unk, "sınıf bilgisi profilde yok")
	}
	if p.MinGPA > 0 {
		switch {
		case who.GPA == 0:
			unk = append(unk, fmt.Sprintf("ortalama profilde yok (en az %.2f isteniyor)", p.MinGPA))
		case who.GPA < p.MinGPA:
			no = append(no, fmt.Sprintf("ortalaman %.2f, en az %.2f isteniyor", who.GPA, p.MinGPA))
		}
	}
	if len(p.Departments) > 0 {
		switch {
		case strings.TrimSpace(who.Field) == "":
			unk = append(unk, "bölüm profilde yok")
		case !departmentMatches(p.Departments, who.Field):
			unk = append(unk, "bölümün listelenen bölümlerle eşleşmiyor, programa bakarak doğrula")
		}
	}
	switch {
	case len(no) > 0:
		return Eligibility{Verdict: Ineligible, Reasons: no}
	case len(unk) > 0:
		return Eligibility{Verdict: Unknown, Reasons: unk}
	case len(p.Classes) == 0 && !p.NewGradOK && p.MinGPA == 0 && len(p.Departments) == 0:
		return Eligibility{Verdict: Unknown, Reasons: []string{"programın koşulları bilinmiyor"}}
	}
	return Eligibility{Verdict: Eligible, Reasons: []string{"profilin koşullara uyuyor"}}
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
	var who Person
	if pr == nil || len(pr.Education) == 0 {
		return who
	}
	if cy, ok := profile.ClassYearAt(pr, now); ok {
		who.ClassYear, who.Student = cy, true
	}
	// The latest entry (by start date, else list order) describes the user's
	// current standing; its end date tells whether he already graduated.
	e := pr.Education[len(pr.Education)-1]
	for _, c := range pr.Education {
		if c.Start > e.Start {
			e = c
		}
	}
	who.Field = e.Field
	if !who.Student {
		if end, ok := parseLooseDate(e.End); ok && end.Before(now) {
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

// parseLooseDate reads YYYY, YYYY-MM or YYYY-MM-DD. A bare year or month means
// the end of that period, so a "2026" graduation counts from 2027 on.
func parseLooseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range []string{"2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(l, s); err == nil {
			switch l {
			case "2006":
				return t.AddDate(1, 0, 0), true
			case "2006-01":
				return t.AddDate(0, 1, 0), true
			}
			return t, true
		}
	}
	return time.Time{}, false
}
