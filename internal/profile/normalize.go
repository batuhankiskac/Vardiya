package profile

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// idPattern is the shape of every ID: dot-separated lowercase segments.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)*$`)

// Normalize trims text, drops empty entries (one that only lacks its name stays:
// Validate asks for the name instead of losing the rest), makes every slice non-nil and
// assigns IDs to anything without one. Existing IDs are never changed, so it
// is safe to call repeatedly (idempotent).
func Normalize(p *Profile) {
	p.SchemaVersion = SchemaVersion
	b := &p.Basics
	b.Name, b.Email, b.Phone, b.City = strings.TrimSpace(b.Name), strings.TrimSpace(b.Email), strings.TrimSpace(b.Phone), strings.TrimSpace(b.City)
	links := []Link{}
	for _, l := range b.Links {
		l.Label, l.URL = strings.TrimSpace(l.Label), strings.TrimSpace(l.URL)
		if l.URL != "" || l.Label != "" {
			links = append(links, l)
		}
	}
	b.Links = links

	used := map[string]bool{}
	collect := func(id string) {
		if id != "" {
			used[id] = true
		}
	}
	// First pass: reserve every ID already present so new ones never collide.
	for _, e := range p.Education {
		collect(e.ID)
	}
	for _, e := range p.Experience {
		collect(e.ID)
		for _, bl := range e.Bullets {
			collect(bl.ID)
		}
	}
	for _, e := range p.Projects {
		collect(e.ID)
		for _, bl := range e.Bullets {
			collect(bl.ID)
		}
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			collect(s.ID)
		}
	}
	for _, e := range p.Languages {
		collect(e.ID)
	}
	for _, e := range p.Certifications {
		collect(e.ID)
	}
	for _, e := range p.Licences {
		collect(e.ID)
	}
	for _, e := range p.Answers {
		collect(e.ID)
	}
	newID := func(prefix, name string) string {
		base := prefix + "." + slug(name)
		id := base
		for n := 2; used[id] || p.taken(id, name); n++ {
			id = base + "-" + strconv.Itoa(n)
		}
		used[id] = true
		return id
	}

	edu := []Education{}
	for _, e := range p.Education {
		e.School, e.Degree, e.Field, e.Notes = strings.TrimSpace(e.School), strings.TrimSpace(e.Degree), strings.TrimSpace(e.Field), strings.TrimSpace(e.Notes)
		e.Start, e.End = strings.TrimSpace(e.Start), normEnd(e.End)
		if e.School == "" && e.Degree == "" && e.Field == "" && e.Notes == "" && e.Start == "" && e.End == "" && e.GPA == 0 {
			continue
		}
		if e.ID == "" {
			e.ID = newID("edu", e.School)
		}
		edu = append(edu, e)
	}
	p.Education = edu

	exp := []Experience{}
	for _, e := range p.Experience {
		e.Company, e.Role, e.Type, e.Location = strings.TrimSpace(e.Company), strings.TrimSpace(e.Role), strings.TrimSpace(e.Type), strings.TrimSpace(e.Location)
		e.Start, e.End = strings.TrimSpace(e.Start), normEnd(e.End)
		if e.Company == "" && e.Role == "" && e.Location == "" && e.Start == "" && e.End == "" && !hasText(e.Bullets) {
			continue
		}
		if e.ID == "" {
			e.ID = newID("exp", e.Company)
		}
		e.Bullets = normBullets(p, e.ID, e.Bullets, used)
		exp = append(exp, e)
	}
	p.Experience = exp

	prj := []Project{}
	for _, e := range p.Projects {
		e.Name, e.URL = strings.TrimSpace(e.Name), strings.TrimSpace(e.URL)
		e.Start, e.End = strings.TrimSpace(e.Start), normEnd(e.End)
		e.Tech = cleanStrings(e.Tech)
		if e.Name == "" && e.URL == "" && e.Start == "" && e.End == "" && len(e.Tech) == 0 && !hasText(e.Bullets) {
			continue
		}
		if e.ID == "" {
			e.ID = newID("proj", e.Name)
		}
		e.Bullets = normBullets(p, e.ID, e.Bullets, used)
		prj = append(prj, e)
	}
	p.Projects = prj

	groups := []SkillGroup{}
	for _, g := range p.Skills {
		g.Name = strings.TrimSpace(g.Name)
		items := []Skill{}
		for _, s := range g.Items {
			s.Name, s.Level = strings.TrimSpace(s.Name), strings.TrimSpace(s.Level)
			s.Aliases = cleanStrings(s.Aliases)
			if s.Name == "" && s.Level == "" && len(s.Aliases) == 0 && strings.TrimSpace(s.NameEN+s.NameTR) == "" {
				continue
			}
			if s.ID == "" {
				s.ID = newID("skill", s.Name)
			}
			items = append(items, s)
		}
		if g.Name == "" && len(items) == 0 {
			continue
		}
		g.Items = items
		groups = append(groups, g)
	}
	p.Skills = groups

	langs := []Language{}
	for _, e := range p.Languages {
		e.Language, e.Level, e.Note = strings.TrimSpace(e.Language), strings.TrimSpace(e.Level), strings.TrimSpace(e.Note)
		if e.Language == "" && e.Level == "" && e.Note == "" {
			continue
		}
		if e.ID == "" {
			e.ID = newID("lang", e.Language)
		}
		langs = append(langs, e)
	}
	p.Languages = langs

	certs := []Certification{}
	for _, e := range p.Certifications {
		e.Name, e.Issuer, e.Date, e.URL = strings.TrimSpace(e.Name), strings.TrimSpace(e.Issuer), strings.TrimSpace(e.Date), strings.TrimSpace(e.URL)
		if e.Name == "" && e.Issuer == "" && e.Date == "" && e.URL == "" {
			continue
		}
		if e.ID == "" {
			e.ID = newID("cert", e.Name)
		}
		certs = append(certs, e)
	}
	p.Certifications = certs

	lics := []Licence{}
	for _, e := range p.Licences {
		e.Name, e.Class, e.Issuer = strings.TrimSpace(e.Name), strings.TrimSpace(e.Class), strings.TrimSpace(e.Issuer)
		e.ID = strings.TrimSpace(e.ID)
		e.Date, e.Expires = strings.TrimSpace(e.Date), strings.TrimSpace(e.Expires)
		if e.Name == "" && e.Class == "" && e.Issuer == "" && e.Date == "" && e.Expires == "" {
			continue
		}
		if e.ID == "" {
			e.ID = newID("lic", e.Name+" "+e.Class)
		}
		lics = append(lics, e)
	}
	p.Licences = lics

	pr := &p.Preferences
	pr.TargetRoles, pr.RoleCategories = cleanStrings(pr.TargetRoles), cleanStrings(expandLegacyCategories(pr.RoleCategories))
	pr.EmploymentTypes, pr.Cities = cleanStrings(pr.EmploymentTypes), cleanStrings(pr.Cities)
	pr.ApplicationLanguages = cleanStrings(pr.ApplicationLanguages)
	pr.EarliestStart = strings.TrimSpace(pr.EarliestStart)
	pr.CareerStage = strings.TrimSpace(pr.CareerStage)
	pr.SeniorityLevels = cleanStrings(pr.SeniorityLevels)
	pr.SalaryExpectation, pr.NoticePeriod = strings.TrimSpace(pr.SalaryExpectation), strings.TrimSpace(pr.NoticePeriod)
	p.Basics.MilitaryStatus = strings.TrimSpace(p.Basics.MilitaryStatus)
	p.Basics.Country = strings.TrimSpace(p.Basics.Country)
	if len(p.Basics.Country) == 2 {
		p.Basics.Country = strings.ToUpper(p.Basics.Country)
	} else if cc := contract.CountryNamed(p.Basics.Country); cc != "" { // "Germany"
		p.Basics.Country = cc
	}
	p.Basics.Summary = strings.TrimSpace(p.Basics.Summary)

	ans := []Answer{}
	n := 0
	for _, e := range p.Answers {
		e.Question, e.Answer = strings.TrimSpace(e.Question), strings.TrimSpace(e.Answer)
		if e.Question == "" && e.Answer == "" {
			continue
		}
		if e.ID == "" {
			for {
				n++
				id := "ans." + strconv.Itoa(n)
				if !used[id] {
					e.ID, used[id] = id, true
					break
				}
			}
		}
		ans = append(ans, e)
	}
	p.Answers = ans
	trimLabels(p)
}

// legacyBusiness is the pre-v0.8 catch-all role category that v0.8 split
// into the profession-neutral categories below (see docs/GENERALIZE.md).
// Kept local so the profile package does not depend on a roles migration
// helper; the slugs must stay in sync with internal/roles.All.
const legacyBusiness = "business"

var businessSplit = []string{"finance-accounting", "sales-marketing", "hr-admin", "operations-logistics", "customer-service", "legal"}

// expandLegacyCategories replaces the legacy "business" category with its
// v0.8 successors, keeping order and leaving every other slug untouched.
// Duplicates are removed later by cleanStrings.
func expandLegacyCategories(in []string) []string {
	out := make([]string, 0, len(in))
	for _, c := range in {
		if strings.EqualFold(strings.TrimSpace(c), legacyBusiness) {
			out = append(out, businessSplit...)
			continue
		}
		out = append(out, c)
	}
	return out
}

// normBullets cleans a bullet list and gives new bullets "<item>.b<N>" with
// N one above the largest number ever used under this item (so deleting a
// bullet never makes its ID come back for different text; see RetiredFileName).
func normBullets(p *Profile, itemID string, in []Bullet, used map[string]bool) []Bullet {
	max := 0
	prefix := itemID + ".b"
	for _, b := range in {
		if strings.HasPrefix(b.ID, prefix) {
			if n, err := strconv.Atoi(strings.TrimPrefix(b.ID, prefix)); err == nil && n > max {
				max = n
			}
		}
	}
	out := []Bullet{}
	for _, b := range in {
		b.Text = strings.TrimSpace(b.Text)
		b.Tech = cleanStrings(b.Tech)
		if b.Text == "" && len(b.Tech) == 0 && strings.TrimSpace(b.Evidence) == "" { // else Validate tells
			continue
		}
		if b.ID == "" {
			if b.ID = p.oldBulletID(prefix, b.Text, used); b.ID != "" {
				used[b.ID] = true
			}
		}
		if b.ID == "" {
			for {
				max++
				id := prefix + strconv.Itoa(max)
				if !used[id] && !p.taken(id, b.Text) {
					b.ID, used[id] = id, true
					break
				}
			}
		}
		out = append(out, b)
	}
	return out
}

func hasText(bs []Bullet) bool {
	for _, b := range bs {
		if strings.TrimSpace(b.Text) != "" {
			return true
		}
	}
	return false
}

func normEnd(s string) string {
	s = strings.TrimSpace(s)
	switch textnorm.Fold(s) {
	case "present", "devam", "devam ediyor", "current", "halen":
		return ""
	}
	return s
}

func cleanStrings(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		k := textnorm.Fold(s)
		if s == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}

// slug makes the readable middle part of an ID from a name: the first word,
// folded to [a-z0-9], at most 12 characters.
func slug(name string) string {
	words := strings.Fields(textnorm.Key(name))
	if len(words) == 0 {
		return "item"
	}
	w := words[0]
	if len([]rune(w)) < 3 && len(words) > 1 {
		w += words[1]
	}
	var b strings.Builder
	for _, r := range w {
		if r < 128 {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 12 {
		s = s[:12]
	}
	if s == "" {
		return "item"
	}
	return s
}

var reClassWord = regexp.MustCompile(`(?i)^class\s+|([\p{L}\d])\s+(?:s[ıi]n[ıi]f[ıi]?|class)$`)

// ClassCode is the class alone ("B" of "B sınıfı"): every reader adds the word
// itself. Normalize keeps the text as written: another text would change
// MatchVersion and mark every score and package of the user as outdated.
func (l Licence) ClassCode() string {
	return reClassWord.ReplaceAllString(strings.TrimSpace(l.Class), "$1")
}
