package apply

import (
	"regexp"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// bulletSuffix is the ".bN" tail of a bullet ID; trimming it gives the item.
// The tail format is assigned by profile's normBullets ("<item>.b<N>"), the
// single owner of the fact-ID format (see profile.CopiedFactID).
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
	p = profile.Grounds(p)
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
	stated := grounding.StatedBy(p, now)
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
