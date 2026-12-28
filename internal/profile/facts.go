package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Fact is one citable statement with its stable ID.
type Fact struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // summary | education | experience | project | skill | language | certification | licence
	Text string `json:"text"`
}

// Facts lists every citable fact in profile order. Item headers are facts
// too (so "studies Computer Engineering" can be cited without a bullet).
func Facts(p *Profile) []Fact { return factsIn(p, func(tr, _ string) string { return tr }) }

// DisplayFacts is Facts with the words added around the user's own text
// ("devam", "staj") in the interface language: Facts goes into prompts and
// checks, this one is shown to the user.
func DisplayFacts(p *Profile) []Fact {
	return factsIn(p, func(_, key string) string { return i18n.L(i18n.KeyProfileFact(key)) })
}

func factsIn(p *Profile, word factWord) []Fact {
	var out []Fact
	if t := strings.TrimSpace(p.Basics.Summary); t != "" {
		out = append(out, Fact{SummaryFactID, "summary", strings.Join(strings.Fields(t), " ")})
	}
	for _, e := range p.Education {
		out = append(out, Fact{e.ID, "education", educationText(e, word)})
	}
	for _, e := range p.Experience {
		out = append(out, Fact{e.ID, "experience", join(", ", join(" @ ", e.Role, e.Company), span(e.Start, e.End, word), e.Location, typeLabel(e.Type, word))})
		for _, b := range e.Bullets {
			out = append(out, Fact{b.ID, "experience", factBullet(b, word)})
		}
	}
	for _, e := range p.Projects {
		head := e.Name
		if len(e.Tech) > 0 {
			head += " (" + strings.Join(e.Tech, ", ") + ")"
		}
		out = append(out, Fact{e.ID, "project", join(", ", head, span(e.Start, e.End, word))})
		for _, b := range e.Bullets {
			out = append(out, Fact{b.ID, "project", factBullet(b, word)})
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
	for _, l := range p.Licences {
		out = append(out, Fact{l.ID, "licence", LicenceText(l)})
	}
	return out
}

// SummaryFactID is the fact ID of basics.summary (the user's own profile
// paragraph). It is not stored in the YAML: the summary has no ID field.
const SummaryFactID = "basics.summary"

// LicenceText is the citable text of a licence: "Sürücü belgesi, sınıf B,
// Emniyet Genel Müdürlüğü, 2019, geçerlilik 2029".
func LicenceText(l Licence) string {
	name := l.Name
	if l.NameEN != "" && l.NameEN != l.Name {
		name += " / " + l.NameEN
	}
	class := ""
	if l.Class != "" {
		class = "sınıf/class " + l.ClassCode()
	}
	exp := ""
	if l.Expires != "" {
		exp = "geçerlilik/valid until " + l.Expires
	}
	return join(", ", name, class, l.Issuer, l.Date, exp)
}

// FactIDs returns the set of valid fact IDs.
func FactIDs(p *Profile) map[string]bool {
	m := map[string]bool{}
	for _, f := range Facts(p) {
		m[f.ID] = true
	}
	return m
}

// CopiedFactID returns the fact ID inside a string the model copied from a
// prompt: PromptText renders every fact as "[id] text" and models echo the
// brackets back, so consumers trim them before validating against FactIDs.
// The ID format itself (<prefix>.<slug>, bullets "<item>.bN") is assigned in
// normalize.go; this helper, PromptText and normBullets must change together.
func CopiedFactID(s string) string { return strings.Trim(s, "[] \t\n") }

// factWord gives a word of a fact text: the Turkish one or the message of key.
type factWord func(tr, key string) string

func educationText(e Education, word factWord) string {
	t := join(", ", e.School, join(" ", e.Field, paren(e.Degree)), span(e.Start, e.End, word))
	if e.GPA > 0 {
		scale := e.GPAScale
		if scale == 0 {
			scale = 4
		}
		t += ", " + word("GNO", "gpa") + " " + strconv.FormatFloat(e.GPA, 'f', -1, 64) + "/" + strconv.FormatFloat(scale, 'f', -1, 64)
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
func factBullet(b Bullet, word factWord) string {
	t := bulletText(b)
	if e := strings.TrimSpace(b.Evidence); e != "" {
		t += " (" + word("kullanıcının notu", "note") + ": " + strings.Join(strings.Fields(e), " ") + ")"
	}
	return t
}

func typeLabel(t string, word factWord) string {
	switch t {
	case "internship":
		return word("staj", "internship")
	case "part_time":
		return word("yarı zamanlı", "part_time")
	case "volunteer":
		return word("gönüllü", "volunteer")
	case "freelance":
		return word("serbest", "freelance")
	case "apprenticeship":
		return word("çıraklık", "apprenticeship")
	case "seasonal":
		return word("sezonluk", "seasonal")
	case "self_employed":
		return word("serbest meslek", "self_employed")
	}
	return ""
}

func paren(s string) string {
	if s == "" {
		return ""
	}
	return "(" + s + ")"
}

func span(start, end string, word factWord) string {
	switch {
	case start == "" && end == "":
		return ""
	case end == "":
		return start + "–" + word("devam", "ongoing")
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
// plus the derived situation (career stage, total experience, current role;
// class year and graduation only for students) and the preferences that bear
// on fit. Contact details and the answer bank are left out.
func PromptText(p *Profile, now time.Time) string {
	var sb strings.Builder
	stage := p.Stage(now)
	student := p.StudentMode(now)
	if stage != "" {
		sb.WriteString("Career stage: " + stageText(stage) + "\n")
	}
	if student {
		var under []string // every study under way of which something is known
		for _, s := range Studies(p, now) {
			var parts []string
			if cy, ok := ClassYearAt(s, now); ok {
				parts = append(parts, fmt.Sprintf("class year %d", cy))
			}
			if e, _ := CurrentEducation(s, now); studying(e, now) {
				if gy, ok := GraduationYear(s, now); ok {
					parts = append(parts, fmt.Sprintf("expected graduation %d", gy))
				}
			}
			if len(parts) > 0 {
				under = append(under, strings.Join(parts, ", "))
			}
		}
		if len(under) > 0 {
			sb.WriteString("Situation: currently a student, " + strings.Join(under, "; in another study at the same time: ") + "\n")
		} else if gy, ok := GraduationYear(p, now); ok {
			fmt.Fprintf(&sb, "Situation: graduated %d\n", gy)
		}
	} else if gy, ok := GraduationYear(p, now); ok && gy <= now.Year() {
		fmt.Fprintf(&sb, "Highest/latest education completed %d\n", gy)
	}
	if line := experienceLine(p, now); line != "" {
		sb.WriteString(line + "\n")
	}
	pr := p.Preferences
	if len(pr.TargetRoles) > 0 {
		sb.WriteString("Target roles: " + strings.Join(pr.TargetRoles, ", ") + "\n")
	}
	if len(pr.SeniorityLevels) > 0 {
		sb.WriteString("Wanted seniority: " + strings.Join(pr.SeniorityLevels, ", ") + "\n")
	}
	if pr.EarliestStart != "" {
		sb.WriteString("Earliest start: " + pr.EarliestStart + "\n")
	}
	if student && pr.MandatoryInternship {
		sb.WriteString("Needs a mandatory internship for the degree\n")
	}
	var willing []string
	if pr.WillingToRelocate {
		willing = append(willing, "relocate")
	}
	if pr.WillingToTravel {
		willing = append(willing, "travel for work")
	}
	if pr.ShiftWorkOK {
		willing = append(willing, "work shifts")
	}
	if len(willing) > 0 {
		sb.WriteString("Willing to: " + strings.Join(willing, ", ") + "\n")
	}
	sections := []struct{ kind, title string }{
		{"summary", "SUMMARY (candidate's own words)"},
		{"experience", "EXPERIENCE"}, {"education", "EDUCATION"}, {"licence", "LICENCES"},
		{"certification", "CERTIFICATIONS"}, {"skill", "SKILLS"}, {"language", "LANGUAGES"}, {"project", "PROJECTS"},
	}
	if student {
		sections = []struct{ kind, title string }{
			{"summary", "SUMMARY (candidate's own words)"},
			{"education", "EDUCATION"}, {"experience", "EXPERIENCE"}, {"project", "PROJECTS"},
			{"skill", "SKILLS"}, {"language", "LANGUAGES"}, {"certification", "CERTIFICATIONS"}, {"licence", "LICENCES"},
		}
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

// stageText is the English description of a career stage for prompts.
func stageText(stage string) string {
	switch stage {
	case StageStudent:
		return "student"
	case StageNewGrad:
		return "new graduate / early career"
	case StageExperienced:
		return "experienced professional"
	case StageCareerChange:
		return "career changer (moving into a new field; earlier experience is from another field)"
	}
	return stage
}

// paidTypes are the experience types that count as work experience for the
// total-years line (volunteering and internships do not).
var paidTypes = map[string]bool{"": true, "full_time": true, "part_time": true, "freelance": true, "self_employed": true, "seasonal": true, "apprenticeship": true}

// ExperienceYears is the total length of paid work experience in years,
// rounded to halves.
func ExperienceYears(p *Profile, now time.Time) float64 {
	return math.Round(WorkedYears(p, now)*2) / 2
}

// WorkedYears is the same as it is, with overlapping periods counted once.
// Entries without a parseable start are skipped; an empty end means "until now".
func WorkedYears(p *Profile, now time.Time) float64 {
	type iv struct{ a, b time.Time }
	var ivs []iv
	for _, e := range p.Experience {
		if !paidTypes[e.Type] {
			continue
		}
		s, ok := parseDate(e.Start)
		if !ok {
			continue
		}
		end := now
		if e.End != "" {
			t, ok := parseDate(e.End)
			if !ok {
				continue
			}
			// A month-precision end date means "through that month".
			end = t.AddDate(0, 1, 0)
			if len(e.End) == 4 {
				end = t.AddDate(1, 0, 0)
			}
		}
		if end.After(now) {
			end = now
		}
		if end.After(s) {
			ivs = append(ivs, iv{s, end})
		}
	}
	sort.Slice(ivs, func(i, j int) bool { return ivs[i].a.Before(ivs[j].a) })
	var total time.Duration
	var cur iv
	for i, v := range ivs {
		if i == 0 {
			cur = v
			continue
		}
		if !v.a.After(cur.b) {
			if v.b.After(cur.b) {
				cur.b = v.b
			}
			continue
		}
		total += cur.b.Sub(cur.a)
		cur = v
	}
	if len(ivs) > 0 {
		total += cur.b.Sub(cur.a)
	}
	return total.Hours() / 24 / 365.25
}

// LatestExperience is the ongoing (or most recently ended) experience entry.
func LatestExperience(p *Profile) (Experience, bool) {
	var best Experience
	found := false
	key := func(e Experience) string {
		if e.End == "" {
			return "9999"
		}
		return e.End
	}
	for _, e := range p.Experience {
		if e.Type == "volunteer" {
			continue
		}
		if !found || key(e) > key(best) || (key(e) == key(best) && e.Start > best.Start) {
			best, found = e, true
		}
	}
	return best, found
}

// experienceLine is "Total experience ≈ 6.5 years; current role: X at Y".
func experienceLine(p *Profile, now time.Time) string {
	var parts []string
	if y := ExperienceYears(p, now); y > 0 {
		parts = append(parts, "Total work experience ≈ "+strconv.FormatFloat(y, 'f', -1, 64)+" years")
	}
	if e, ok := LatestExperience(p); ok && (e.Role != "" || e.Company != "") {
		label := "last role"
		if e.End == "" {
			label = "current role"
		}
		parts = append(parts, label+": "+join(" at ", e.Role, e.Company))
	}
	return strings.Join(parts, "; ")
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
	for _, l := range p.Licences {
		sb.WriteString(join(" ", l.Name, l.NameEN, l.Class) + ". ")
	}
	if p.Basics.Summary != "" {
		sb.WriteString(p.Basics.Summary + " ")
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
// the keyword prefilter), plus licence names and the tools/technologies named
// in bullets and projects.
func SkillTerms(p *Profile) []string {
	var out []string
	for _, g := range p.Skills {
		for _, s := range g.Items {
			out = append(out, s.Name)
			out = append(out, s.Aliases...)
		}
	}
	for _, l := range p.Licences {
		out = append(out, l.Name)
		if l.NameEN != "" {
			out = append(out, l.NameEN)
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

// StudyEnd is the day an education entry is over. A month counts to its last
// day; a bare year ends with the summer, before the next academic year.
func StudyEnd(s string) (time.Time, bool) {
	t, ok := parseDate(s)
	switch {
	case !ok:
	case len(s) == 4:
		t = t.AddDate(0, 8, 0)
	case len(s) == 7:
		t = t.AddDate(0, 1, 0)
	}
	return t, ok
}

// studying reports whether e is unfinished at now.
func studying(e Education, now time.Time) bool {
	if e.End == "" {
		return e.Start != "" || e.ClassYear > 0
	}
	end, ok := StudyEnd(e.End)
	return ok && !end.Before(now.AddDate(0, 0, -1))
}

// CurrentEducation is the ongoing (or latest ending) education entry.
func CurrentEducation(p *Profile, now time.Time) (Education, bool) {
	var best Education
	var bestKey time.Time
	found := false
	for _, e := range p.Education {
		var key time.Time // no dates at all: sorts first
		if studying(e, now) {
			key = now.AddDate(100, 0, 0) // ongoing sorts last
		}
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
// After the end date there is none; else an explicit class_year wins, otherwise it is derived from the start date
// assuming a September start (Turkish academic year).
func ClassYearAt(p *Profile, now time.Time) (int, bool) {
	e, ok := CurrentEducation(p, now)
	if !ok {
		return 0, false
	}
	if e.End != "" {
		if end, ok := StudyEnd(e.End); ok && end.Before(now.AddDate(0, 0, -1)) {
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
// master's and associate degrees default to 2, an explicit start/end span wins).
func ProgramYears(p *Profile, now time.Time) int {
	e, ok := CurrentEducation(p, now)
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
	if IsPostgrad(e.Degree) || degreeRank(e.Degree) == rankAssociate {
		return 2
	}
	return 4
}

// Studies returns the profile once for every study that is under way, each with that
// one only next to what is finished: a double major is in the third year of one and in the
// fourth of the other, and may apply with either. The current education (see
// CurrentEducation) comes first; with one study or none it is p alone.
func Studies(p *Profile, now time.Time) []*Profile {
	var done, open []Education
	for _, e := range p.Education {
		if studying(e, now) {
			open = append(open, e)
		} else {
			done = append(done, e)
		}
	}
	if len(open) < 2 {
		return []*Profile{p}
	}
	cur, _ := CurrentEducation(p, now)
	var out []*Profile
	for _, e := range open {
		c := *p
		c.Education = append(slices.Clone(done), e)
		if e.ID == cur.ID && e.Start == cur.Start && e.End == cur.End && e.Field == cur.Field {
			out = slices.Insert(out, 0, &c)
		} else {
			out = append(out, &c)
		}
	}
	return out
}

// GraduationYear is the year of the current (or latest) education's end. That of a
// study under way without an end date is unknown, whatever school ended before, and so
// is that of a higher degree without any dates.
func GraduationYear(p *Profile, now time.Time) (int, bool) {
	if e, ok := CurrentEducation(p, now); ok && e.End == "" && studying(e, now) {
		return 0, false
	}
	best, rank := 0, 0
	for _, e := range p.Education {
		if t, ok := parseDate(e.End); ok && t.Year() > best {
			best, rank = t.Year(), levelOf(e)
		}
	}
	for _, e := range p.Education {
		if e.Start == "" && e.End == "" && e.ClassYear == 0 && levelOf(e) > rank {
			return 0, false
		}
	}
	return best, best > 0
}

// levelOf is the rank of the degree of e. One without a known name counts as a
// bachelor's degree, unless the school tells otherwise.
func levelOf(e Education) int {
	if r := degreeRank(e.Degree); r > 0 {
		return r
	}
	if f := " " + textnorm.Key(e.Degree+" "+e.School) + " "; strings.Contains(f, " lise") || strings.Contains(f, " high school ") {
		return rankSchool
	}
	return rankBachelor
}

// EarlierDegreeYears are the years of the first degrees, which count beside a later
// study (a master's degree, a second university); schools before university do not.
func EarlierDegreeYears(p *Profile) []int {
	var out []int
	for _, e := range p.Education {
		if r := levelOf(e); r == rankSchool || r >= rankMaster {
			continue
		}
		if t, ok := parseDate(e.End); ok {
			out = append(out, t.Year())
		}
	}
	return out
}

// Graduate returns the profile with its finished education only, when a higher degree is
// among it and another study is under way: such a person is a graduate as well.
// sure is false when no finished entry has a degree of a known name: it may be a BTech or
// an exchange term.
func Graduate(p *Profile, now time.Time) (g *Profile, sure, ok bool) {
	c := *p
	c.Education = slices.DeleteFunc(slices.Clone(p.Education), func(e Education) bool { return studying(e, now) })
	higher := slices.ContainsFunc(c.Education, func(e Education) bool { return e.End != "" && levelOf(e) > rankSchool })
	sure = slices.ContainsFunc(c.Education, func(e Education) bool { return e.End != "" && degreeRank(e.Degree) > rankSchool })
	return &c, sure, higher && len(c.Education) < len(p.Education)
}

// IsPostgrad reports whether a degree name is a master's or doctorate.
func IsPostgrad(degree string) bool {
	return degreeRank(degree) >= rankMaster
}

const (
	rankSchool = iota + 1
	rankAssociate
	rankBachelor
	rankMaster
	rankDoctorate
)

// degreeRank orders degree names; 0 is a name it does not know.
func degreeRank(degree string) int {
	d := " " + textnorm.Key(strings.ReplaceAll(degree, ".", "")) + " " // "Ph.D.", "M.A."
	has := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(d, k) {
				return true
			}
		}
		return false
	}
	switch {
	case has("doktora", "phd", "doctorate", "doctoral", "doctor of philosophy", " dphil ", "sanatta yeterlik"):
		return rankDoctorate
	case has("yuksek lisans", "lisansustu", "master", "msc", "mba", " ma ", " ms ", " llm ", " meng ", " mfa ", " mph ", " mphil ", " mres "):
		return rankMaster
	case has("on lisans", "onlisans", "associate"):
		return rankAssociate
	case has("lisans", "bachelor", "undergraduate", " bsc ", " ba ", " bs ", " beng ", " llb "):
		return rankBachelor
	case has(" lise", "high school"):
		return rankSchool
	}
	return 0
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
