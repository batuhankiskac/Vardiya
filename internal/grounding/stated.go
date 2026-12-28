package grounding

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Stated is what a person may say about time and pay without citing a fact.
type Stated struct {
	Texts []string // start date with its day, notice period, expected pay, total years
	years map[string]bool
	// months are the same lengths in months, class are the years of study, one for each.
	months map[int]bool
	class  map[string]bool
}

// StatedBy reads it from the profile. The years are the total work experience and
// the time in each job and with each employer, computed from the dates.
func StatedBy(p *profile.Profile, now time.Time) Stated {
	pr := p.Preferences
	st := Stated{Texts: []string{pr.EarliestStart, pr.NoticePeriod, pr.SalaryExpectation}, years: map[string]bool{}, months: map[int]bool{}, class: map[string]bool{}}
	for _, s := range profile.Studies(p, now) {
		if cy, ok := profile.ClassYearAt(s, now); ok {
			st.class[strconv.Itoa(cy)] = true
		}
	}
	if d, err := time.Parse(time.DateOnly, pr.EarliestStart); err == nil {
		st.Texts = append(st.Texts, strconv.Itoa(d.Day())) // "15 March 2027"
	}
	span := func(p *profile.Profile) {
		y, exact := profile.ExperienceYears(p, now), profile.WorkedYears(p, now) // 10.5 years are "over 10" and "nearly 11"
		for _, n := range []float64{y, math.Floor(y), math.Ceil(y), math.Floor(exact), math.Ceil(exact)} {
			if n > 0 {
				st.years[strconv.FormatFloat(n, 'f', -1, 64)] = true
			}
		}
		for _, n := range []float64{math.Floor(exact*12) - 1, math.Floor(exact * 12), math.Ceil(exact * 12)} { // with and without the last month
			if n > 0 {
				st.months[int(n)] = true
			}
		}
	}
	span(p)
	if y := profile.ExperienceYears(p, now); y > 0 { // the prompts state this one
		st.Texts = append(st.Texts, strconv.FormatFloat(y, 'f', -1, 64))
	}
	at := map[string][]profile.Experience{}
	for _, e := range p.Experience {
		k := textnorm.Key(e.Company)
		e.Type = "" // of an internship or voluntary work too
		at[k] = append(at[k], e)
		span(&profile.Profile{Experience: []profile.Experience{e}})
	}
	for _, es := range at {
		span(&profile.Profile{Experience: es})
	}
	return st
}

var reYears = regexp.MustCompile(`(?i)(?:%\s?|\p{L}+[ -])?[\p{L}\d][\p{L}\d.,]*\+?(?: full| tam)?[ -](?:years?|yrs?|y[ıi]l\p{L}*|sene\p{L}*)`)

var (
	reMonths = regexp.MustCompile(`(?i)[\p{L}\d]+[ -](?:months?|ay|ayl[ıi]k|ayd[ıi]r|ay[ıi]n?)(?:[^\p{L}]|$)`)
	// "3 yıl 10 ay", "3 years and 10 months"
	reYearsMonths = regexp.MustCompile(`(?i)([\p{L}\d]+)[ -](?:years?|yrs?|y[ıi]l|sene),?(?: and| ve)? ([\p{L}\d]+)[ -](?:months?|ay|ayl[ıi]k|ayd[ıi]r)(?:[^\p{L}]|$)`)
	// "3. sınıf öğrencisi", "3rd-year student", "class year 3"
	reClass = regexp.MustCompile(`(?i)([1-7])(?:\.? ?s[ıi]n[ıi]f\p{L}*|(?:st|nd|rd|th)[ -]year)|(?:class )?year ([1-7])\b`)
)

// ownClass tells "3. sınıf hemşirelik öğrencisiyim" and "3. sınıftayım" from the
// pupils one teaches and from a hotel, by the class and what follows it.
func ownClass(class, after string) bool {
	if !strings.Contains(class, "sinif") || reMyClass.MatchString(class) {
		return true
	}
	if i := strings.IndexAny(after, ".,;:!?()|•·\n"); i >= 0 {
		after = after[:i]
	}
	return strings.TrimSpace(after) == "" || reStudent.MatchString(after)
}

var (
	reMyClass = regexp.MustCompile(`sinif(?:im|(?:ta|inda)(?:yim|sin|siniz|yken|ydim))$`)
	reStudent = regexp.MustCompile(`^(?:\s+\pL+){0,4}?\s+(?:ogrenci(?:si)?(?:yim|sin|siniz|yiz|yken|ydim|ydin|dir)?|ogrencilig\pL*|oku(?:yorum|yorsun|yorsunuz|rken|makta\pL*|dugum\pL*|yup|yor|yan(?:\s+\pL+){0,2}?\s+\pL*(?:yim|yum))|devam)(?:\P{L}|$)`)
)

// Count reads one number, written in digits or as a word; the ambiguous words
// ("altı") are numbers here, beside a unit.
func Count(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return numberWords[textnorm.Fold(s)]
}

// WithoutYears blanks the lengths of time that are right ("for seven years") and
// the own year of study, so that they are not read as invented numbers. Any
// other "seven" stays: "7 yıldızlı otel" is about stars, "%7 yıllık artış" about a rate.
func (st Stated) WithoutYears(text string) string {
	if len(st.years)+len(st.months) > 0 {
		text = withHalves(text)
	}
	if locs := reClass.FindAllStringIndex(text, -1); len(st.class) > 0 {
		for _, loc := range slices.Backward(locs) {
			m := text[loc[0]:loc[1]]
			if g := reClass.FindStringSubmatch(m); st.class[g[1]+g[2]] && ownClass(textnorm.Fold(m), textnorm.Fold(text[loc[1]:])) {
				text = text[:loc[0]] + " " + text[loc[1]:]
			}
		}
	}
	text = reYearsMonths.ReplaceAllStringFunc(text, func(m string) string {
		g := reYearsMonths.FindStringSubmatch(m)
		if y, mo := Count(g[1]), Count(g[2]); y > 0 && mo > 0 && mo < 12 && st.months[y*12+mo] {
			return " "
		}
		return m
	})
	text = reMonths.ReplaceAllStringFunc(text, func(m string) string {
		if w, _, _ := strings.Cut(strings.ReplaceAll(m, "-", " "), " "); st.months[Count(w)] {
			return " "
		}
		return m
	})
	return reYears.ReplaceAllStringFunc(text, func(m string) string {
		if m[0] == '%' || strings.Contains(textnorm.Fold(m), "yildiz") {
			return m
		}
		ns := NumbersIn(m)
		for _, n := range ns {
			if !st.years[n.Norm] {
				return m
			}
		}
		if len(ns) == 0 {
			return m
		}
		return " "
	})
}
