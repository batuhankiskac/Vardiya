package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Fact is one citable statement with its stable ID.
type Fact struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // education | experience | project | skill | language | certification
	Text string `json:"text"`
}

// Facts lists every citable fact in profile order. Item headers are facts
// too (so "studies Computer Engineering" can be cited without a bullet).
func Facts(p *Profile) []Fact {
	var out []Fact
	for _, e := range p.Education {
		out = append(out, Fact{e.ID, "education", educationText(e)})
	}
	for _, e := range p.Experience {
		out = append(out, Fact{e.ID, "experience", join(", ", e.Role+" @ "+e.Company, span(e.Start, e.End), e.Location, typeLabel(e.Type))})
		for _, b := range e.Bullets {
			out = append(out, Fact{b.ID, "experience", factBullet(b)})
		}
	}
	for _, e := range p.Projects {
		head := e.Name
		if len(e.Tech) > 0 {
			head += " (" + strings.Join(e.Tech, ", ") + ")"
		}
		out = append(out, Fact{e.ID, "project", join(", ", head, span(e.Start, e.End))})
		for _, b := range e.Bullets {
			out = append(out, Fact{b.ID, "project", factBullet(b)})
		}
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			t := s.Name
			if s.Level != "" {
				t += " (" + s.Level + ")"
			}
			if len(s.Aliases) > 0 {
				t += " aka " + strings.Join(s.Aliases, ", ")
			}
			out = append(out, Fact{s.ID, "skill", t})
		}
	}
	for _, l := range p.Languages {
		out = append(out, Fact{l.ID, "language", join(": ", l.Language, l.Level)})
	}
	for _, c := range p.Certifications {
		out = append(out, Fact{c.ID, "certification", join(", ", c.Name, c.Issuer, c.Date)})
	}
	return out
}

// FactIDs returns the set of valid fact IDs.
func FactIDs(p *Profile) map[string]bool {
	m := map[string]bool{}
	for _, f := range Facts(p) {
		m[f.ID] = true
	}
	return m
}

func educationText(e Education) string {
	t := join(", ", e.School, join(" ", e.Field, paren(e.Degree)), span(e.Start, e.End))
	if e.GPA > 0 {
		scale := e.GPAScale
		if scale == 0 {
			scale = 4
		}
		t += ", GNO " + strconv.FormatFloat(e.GPA, 'f', -1, 64) + "/" + strconv.FormatFloat(scale, 'f', -1, 64)
	}
	if e.Notes != "" {
		t += ". " + e.Notes
	}
	return t
}

func bulletText(b Bullet) string {
	if len(b.Tech) > 0 {
		return b.Text + " [" + strings.Join(b.Tech, ", ") + "]"
	}
	return b.Text
}

// factBullet is the citable text of a bullet: its text and technologies plus
// the user's own answers it was strengthened from (evidence grounds numbers
// and details the short text leaves out).
func factBullet(b Bullet) string {
	t := bulletText(b)
	if e := strings.TrimSpace(b.Evidence); e != "" {
		t += " (kullanıcının notu: " + strings.Join(strings.Fields(e), " ") + ")"
	}
	return t
}

func typeLabel(t string) string {
	switch t {
	case "internship":
		return "staj"
	case "part_time":
		return "yarı zamanlı"
	case "volunteer":
		return "gönüllü"
	case "freelance":
		return "serbest"
	}
	return ""
}

func paren(s string) string {
	if s == "" {
		return ""
	}
	return "(" + s + ")"
}

func span(start, end string) string {
	switch {
	case start == "" && end == "":
		return ""
	case end == "":
		return start + "–devam"
	}
	return start + "–" + end
}

func join(sep string, parts ...string) string {
	var keep []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, sep)
}

// PromptText renders the profile for an LLM: one "[id] text" line per fact,
// plus the derived situation (class year, graduation) and preferences that
// bear on fit. Contact details and the answer bank are left out.
func PromptText(p *Profile, now time.Time) string {
	var sb strings.Builder
	if cy, ok := ClassYearAt(p, now); ok {
		fmt.Fprintf(&sb, "Situation: currently a student, class year %d", cy)
		if gy, ok := GraduationYear(p); ok {
			fmt.Fprintf(&sb, ", expected graduation %d", gy)
		}
		sb.WriteString("\n")
	} else if gy, ok := GraduationYear(p); ok {
		fmt.Fprintf(&sb, "Situation: graduated %d\n", gy)
	}
	pr := p.Preferences
	if len(pr.TargetRoles) > 0 {
		sb.WriteString("Target roles: " + strings.Join(pr.TargetRoles, ", ") + "\n")
	}
	if pr.EarliestStart != "" {
		sb.WriteString("Earliest start: " + pr.EarliestStart + "\n")
	}
	if pr.MandatoryInternship {
		sb.WriteString("Needs a mandatory internship for the degree\n")
	}
	sections := []struct{ kind, title string }{
		{"education", "EDUCATION"}, {"experience", "EXPERIENCE"}, {"project", "PROJECTS"},
		{"skill", "SKILLS"}, {"language", "LANGUAGES"}, {"certification", "CERTIFICATIONS"},
	}
	facts := Facts(p)
	gone := SupersededBy(p)
	for _, s := range sections {
		first := true
		for _, f := range facts {
			if f.Kind != s.kind || gone[f.ID] != "" {
				continue
			}
			if first {
				sb.WriteString("\n" + s.title + "\n")
				first = false
			}
			fmt.Fprintf(&sb, "[%s] %s\n", f.ID, f.Text)
		}
	}
	return strings.TrimSpace(sb.String())
}

// SearchText is the text the keyword and embedding prefilters compare with
// job postings: target roles and skills weigh most, bullets add context.
func SearchText(p *Profile) string {
	var sb strings.Builder
	for _, r := range p.Preferences.TargetRoles {
		sb.WriteString(r + ". ")
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			sb.WriteString(s.Name + " " + strings.Join(s.Aliases, " ") + ". ")
		}
	}
	for _, e := range p.Education {
		sb.WriteString(e.Field + " " + e.Degree + ". ")
	}
	for _, e := range p.Experience {
		sb.WriteString(e.Role + ". ")
		for _, b := range e.Bullets {
			sb.WriteString(bulletText(b) + ". ")
		}
	}
	for _, e := range p.Projects {
		sb.WriteString(e.Name + " " + strings.Join(e.Tech, " ") + ". ")
		for _, b := range e.Bullets {
			sb.WriteString(bulletText(b) + ". ")
		}
	}
	return sb.String()
}

// SkillTerms lists skill names and aliases (the high-signal query terms of
// the keyword prefilter), plus technologies named in bullets and projects.
func SkillTerms(p *Profile) []string {
	var out []string
	for _, g := range p.Skills {
		for _, s := range g.Items {
			out = append(out, s.Name)
			out = append(out, s.Aliases...)
		}
	}
	for _, e := range p.Projects {
		out = append(out, e.Tech...)
		for _, b := range e.Bullets {
			out = append(out, b.Tech...)
		}
	}
	for _, e := range p.Experience {
		for _, b := range e.Bullets {
			out = append(out, b.Tech...)
		}
	}
	return out
}

// MatchVersion identifies everything a match result depends on: all facts
// and preferences, but not contact details or the answer bank (editing an
// answer must not invalidate scores). Any change yields a new version.
func MatchVersion(p *Profile) string {
	c := *p
	c.Basics = Basics{}
	c.Answers = nil
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// parseDate reads YYYY, YYYY-MM or YYYY-MM-DD; month and day default to 1.
func parseDate(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// currentEducation is the ongoing (or latest ending) education entry.
func currentEducation(p *Profile, now time.Time) (Education, bool) {
	var best Education
	var bestKey time.Time
	found := false
	for _, e := range p.Education {
		key := now.AddDate(100, 0, 0) // ongoing sorts last
		if e.End != "" {
			t, ok := parseDate(e.End)
			if !ok {
				continue
			}
			key = t
		}
		if !found || key.After(bestKey) {
			best, bestKey, found = e, key, true
		}
	}
	return best, found
}

// ClassYearAt is the user's class year at now (1-7) when he is a student.
// An explicit class_year wins; otherwise it is derived from the start date
// assuming a September start (Turkish academic year).
func ClassYearAt(p *Profile, now time.Time) (int, bool) {
	e, ok := currentEducation(p, now)
	if !ok {
		return 0, false
	}
	if e.End != "" {
		if end, ok := parseDate(e.End); ok && end.Before(now.AddDate(0, 0, -1)) && e.ClassYear == 0 {
			return 0, false // already graduated
		}
	}
	if e.ClassYear > 0 {
		return e.ClassYear, true
	}
	start, ok := parseDate(e.Start)
	if !ok {
		return 0, false
	}
	cy := now.Year() - start.Year()
	if now.Month() >= time.September {
		cy++
	}
	if cy < 1 {
		cy = 1
	}
	if cy > 7 {
		return 0, false
	}
	return cy, true
}

// ProgramYears is the length of the current degree in years (default 4;
// master's degrees default to 2, an explicit start/end span wins).
func ProgramYears(p *Profile, now time.Time) int {
	e, ok := currentEducation(p, now)
	if !ok {
		return 4
	}
	if s, ok1 := parseDate(e.Start); ok1 {
		if en, ok2 := parseDate(e.End); ok2 && en.After(s) {
			if y := int(en.Sub(s).Hours()/24/365 + 0.5); y >= 1 && y <= 7 {
				return y
			}
		}
	}
	if IsPostgrad(e.Degree) {
		return 2
	}
	return 4
}

// GraduationYear is the year of the current (or latest) education's end.
func GraduationYear(p *Profile) (int, bool) {
	best := 0
	for _, e := range p.Education {
		if t, ok := parseDate(e.End); ok && t.Year() > best {
			best = t.Year()
		}
	}
	return best, best > 0
}

// IsPostgrad reports whether a degree name is a master's or doctorate.
func IsPostgrad(degree string) bool {
	d := textnorm.Fold(degree)
	for _, k := range []string{"yuksek lisans", "master", "msc", "m.sc", "doktora", "phd", "mba"} {
		if strings.Contains(d, k) {
			return true
		}
	}
	return false
}

// HasPostgrad reports whether any education entry is a master's or doctorate.
func HasPostgrad(p *Profile) bool {
	for _, e := range p.Education {
		if IsPostgrad(e.Degree) {
			return true
		}
	}
	return false
}

// GPA4 returns the best GPA normalised to a 4.0 scale (0 = not given).
func GPA4(p *Profile) float64 {
	best := 0.0
	for _, e := range p.Education {
		if e.GPA <= 0 {
			continue
		}
		scale := e.GPAScale
		if scale == 0 {
			scale = 4
		}
		if g := e.GPA * 4 / scale; g > best {
			best = g
		}
	}
	return best
}

// LanguageRank maps a CEFR level (or "native") to 1-7; 0 = unknown.
func LanguageRank(level string) int {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "A1":
		return 1
	case "A2":
		return 2
	case "B1":
		return 3
	case "B2":
		return 4
	case "C1":
		return 5
	case "C2":
		return 6
	case "NATIVE":
		return 7
	}
	return 0
}
