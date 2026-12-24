package grounding

import (
	"math"
	"regexp"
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
}

// StatedBy reads it from the profile. The years are the total work experience and
// the time in each job and with each employer, computed from the dates.
func StatedBy(p *profile.Profile, now time.Time) Stated {
	pr := p.Preferences
	st := Stated{Texts: []string{pr.EarliestStart, pr.NoticePeriod, pr.SalaryExpectation}, years: map[string]bool{}}
	if d, err := time.Parse(time.DateOnly, pr.EarliestStart); err == nil {
		st.Texts = append(st.Texts, strconv.Itoa(d.Day())) // "15 March 2027"
	}
	span := func(p *profile.Profile) {
		y := profile.ExperienceYears(p, now) // 10.5 years are "over 10" and "nearly 11"
		for _, n := range []float64{y, math.Floor(y), math.Ceil(y)} {
			if n > 0 {
				st.years[strconv.FormatFloat(n, 'f', -1, 64)] = true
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

// WithoutYears blanks the lengths of time that are right ("for seven years"), so
// that they are not read as invented numbers. Any other "seven" stays: "7
// yıldızlı otel" is about stars, "%7 yıllık artış" about a rate.
func (st Stated) WithoutYears(text string) string {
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
