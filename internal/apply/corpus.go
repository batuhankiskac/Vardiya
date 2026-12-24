package apply

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// bulletSuffix is the ".bN" tail of a bullet ID; trimming it gives the item.
var bulletSuffix = regexp.MustCompile(`\.b\d+$`)

// parentID returns the item ID of a bullet ID ("proj.x.b2" -> "proj.x"),
// or the ID itself for items and skills.
func parentID(id string) string { return bulletSuffix.ReplaceAllString(id, "") }

// factTexts indexes every fact by ID.
func factTexts(p *profile.Profile) map[string]string {
	m := map[string]string{}
	for _, f := range profile.Facts(p) {
		m[f.ID] = f.Text
	}
	return m
}

// groundingTexts are the texts a claim about the person may rest on besides
// the cited facts: name, city and the stated preferences.
func basicsTexts(p *profile.Profile) []string {
	b := p.Basics
	out := []string{b.Name, b.City}
	pr := p.Preferences
	out = append(out, pr.EarliestStart, pr.NoticePeriod, pr.SalaryExpectation, b.MilitaryStatus)
	out = append(out, pr.TargetRoles...)
	return out
}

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
		ns := numbersIn(m)
		for _, n := range ns {
			if !st.years[n.norm] {
				return m
			}
		}
		if len(ns) == 0 {
			return m
		}
		return " "
	})
}

// contactTexts are the e-mail address, phone and links. A text may quote them,
// but their digits do not ground a quantity.
func contactTexts(p *profile.Profile) []string {
	b := p.Basics
	out := []string{b.Email, b.Phone}
	for _, l := range b.Links {
		out = append(out, l.Label, l.URL)
	}
	return out
}

// corpusFor builds the grounding corpus of a text that cites factIDs: the
// facts themselves plus the header of the item each one belongs to (a bullet
// may name its company, project or period). extra texts count as source too.
// Profile is the whole profile so a claim lifted from another fact is told
// apart from an invention.
func corpusFor(p *profile.Profile, factIDs []string, extra []string) Corpus {
	texts := factTexts(p)
	var src []string
	seen := map[string]bool{}
	for _, id := range factIDs {
		for _, k := range []string{id, parentID(id)} {
			if t, ok := texts[k]; ok && !seen[k] {
				seen[k] = true
				src = append(src, t)
			}
		}
	}
	src = append(src, extra...)
	// A confirmed translation of a label is the same fact as the original.
	items := map[string]bool{}
	for _, id := range factIDs {
		items[parentID(id)] = true
	}
	src = append(src, profile.LabelVariantsFor(p, items)...)
	var all []string
	for _, f := range profile.Facts(p) {
		all = append(all, f.Text)
	}
	all = append(all, basicsTexts(p)...)
	all = append(all, profile.LabelVariants(p)...)
	return Corpus{Source: src, Profile: all, Contact: contactTexts(p)}
}

// jobTexts is the posting as grounding for names and numbers in prose.
func jobTexts(j model.Job) []string {
	return []string{j.Company, j.Title, j.Department, j.LocationText, j.City, j.Summary, j.DescriptionText}
}

// letterCorpus grounds a cover letter or form answer: the cited facts, the
// summary, education and licence facts and contact details (a letter may say
// where the person studied, which licence they hold and when they can
// start), and the posting for employer names.
func letterCorpus(p *profile.Profile, factIDs []string, j model.Job) Corpus {
	now := time.Now()
	// The model is given the stage and the availability as computed lines.
	extra := append(basicsTexts(p), stageLine(p, j, now), availabilityLine(p, j, now))
	stated := StatedBy(p, now)
	extra = append(extra, stated.Texts...)
	c := corpusFor(p, append(append([]string{}, factIDs...), letterFactIDs(p)...), extra)
	c.Job = jobTexts(j)
	c.JobCounts, c.JobTitle = true, j.Title
	c.ContactIsSource, c.Stated = true, stated
	return c
}

func joinNonEmpty(sep string, parts ...string) string {
	var keep []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, sep)
}
