package apply

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// BuildCV is BuildCVAt with the current time.
func BuildCV(p *profile.Profile, app Application) typst.CV {
	return BuildCVAt(p, app, time.Now())
}

// maxSummaryRunes caps the summary paragraph so it cannot push the CV over
// one page on its own.
const maxSummaryRunes = 600

// clipSummary shortens a long summary to its last whole sentence, or to a whole
// word when that would leave less than half.
func clipSummary(s string) string {
	if len([]rune(s)) <= maxSummaryRunes {
		return s
	}
	cut := contract.Clip(s, maxSummaryRunes)
	end := 0
	for _, stop := range []string{". ", "! ", "? "} {
		end = max(end, strings.LastIndex(cut+" ", stop)+1)
	}
	if end > len(cut)/2 {
		return cut[:end]
	}
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = strings.TrimRight(cut[:i], " ,;:-–")
	}
	return cut + "…"
}

// summaryWarning tells of a summary paragraph in another language than the CV: it
// is the user's own text and is printed as it is.
func summaryWarning(cv typst.CV) []string {
	if l := contract.DetectLanguage(cv.Summary); cv.Summary != "" && (l == "tr" || l == "en") && l != cv.Lang {
		return []string{i18n.L("apply.summaryLanguage", i18n.L(i18n.KeyLangName(l)))}
	}
	return []string{}
}

// reEscapes: letters outside ASCII as browsers copy them ("ay%C5%9Fe").
var reEscapes = regexp.MustCompile(`(?:%[89A-Fa-f][0-9A-Fa-f])+`)

// shownURL is an address as people read it; the link itself stays.
func shownURL(u string) string {
	return reEscapes.ReplaceAllStringFunc(u, func(s string) string {
		d, err := url.PathUnescape(s)
		if err != nil || !utf8.ValidString(d) || strings.ContainsFunc(d, func(r rune) bool { return !unicode.IsLetter(r) }) {
			return s
		}
		return d
	})
}

// BuildCVAt turns the profile plus the package's bullets into the template
// data. Profile order is kept for experience (chronology); projects follow
// the order of their first selected bullet (relevance); skills the model
// emphasised come first inside their group. Dates are formatted here so the
// template stays dumb.
//
// Section order depends on the career stage at now (see profile.StudentMode):
//   - student / new grad: Education, Experience, Projects, Skills, Languages,
//     Certifications, Licences (the education is the strongest signal);
//   - everyone else: optional summary paragraph, Experience, Education,
//     Licences, Certifications, Skills, Languages, Projects (only if any).
func BuildCVAt(p *profile.Profile, app Application, now time.Time) typst.CV {
	lang := app.Lang
	h := typst.HeadingsFor(lang)
	cv := typst.CV{Lang: lang, Template: typst.NormTemplate(app.Template), Name: p.Basics.Name, Contact: contactLine(p), Sections: []typst.Section{}}
	student := p.StudentMode(now)
	if !student {
		cv.Summary = clipSummary(strings.Join(strings.Fields(p.Basics.Summary), " "))
	}

	// Bullets by item, in package order.
	idx, _ := FactIndex(p)
	byItem := map[string][]string{}
	itemRank := map[string]int{}
	inApp := map[string]bool{}
	for _, b := range app.Bullets {
		inApp[b.FactID] = true
	}
	for i, b := range app.Bullets {
		f, ok := idx[b.FactID]
		if !ok || strings.TrimSpace(b.Text) == "" {
			continue
		}
		// A strengthened bullet replaces its older version; never print both.
		if f.SupersededBy != "" && inApp[f.SupersededBy] {
			continue
		}
		byItem[f.ItemID] = append(byItem[f.ItemID], b.Text)
		if _, seen := itemRank[f.ItemID]; !seen {
			itemRank[f.ItemID] = i
		}
	}
	for _, id := range app.Selection.FactIDs { // bare items (no bullets)
		if f, ok := idx[id]; ok && f.IsItem {
			if _, seen := itemRank[id]; !seen {
				itemRank[id] = len(app.Bullets) + len(itemRank)
			}
		}
	}

	var edu typst.Section
	edu.Heading = h.Education
	for _, e := range p.Education {
		field := profile.Pick(lang, e.Field, e.FieldEN, e.FieldTR)
		degree := profile.Pick(lang, e.Degree, e.DegreeEN, e.DegreeTR)
		sub := joinNonEmpty(", ", field, degreeLabelFor(degree, e.Degree, degree != e.Degree, lang))
		meta := ""
		if e.GPA > 0 {
			scale := e.GPAScale
			if scale == 0 {
				scale = 4
			}
			label := "GNO"
			if lang != "tr" {
				label = "GPA"
			}
			meta = fmt.Sprintf("%s %s/%s", label, strconv.FormatFloat(e.GPA, 'f', -1, 64), strconv.FormatFloat(scale, 'f', -1, 64))
		}
		edu.Entries = append(edu.Entries, typst.Entry{Title: profile.Pick(lang, e.School, e.SchoolEN, e.SchoolTR), Subtitle: sub, Dates: dateSpan(e.Start, e.End, lang), Meta: meta})
	}

	var exp typst.Section
	exp.Heading = h.Experience
	for _, e := range p.Experience {
		if _, ok := itemRank[e.ID]; !ok {
			continue
		}
		role, company := profile.Pick(lang, e.Role, e.RoleEN, e.RoleTR), profile.Pick(lang, e.Company, e.CompanyEN, e.CompanyTR)
		if role == "" { // the profile only insists on the company
			role, company = company, ""
		}
		exp.Entries = append(exp.Entries, typst.Entry{Title: role, Subtitle: company, Dates: dateSpan(e.Start, e.End, lang),
			Meta: joinNonEmpty(" · ", e.Location, experienceType(e.Type, lang)), Bullets: byItem[e.ID]})
	}

	type ranked struct {
		rank  int
		entry typst.Entry
	}
	var projs []ranked
	for _, e := range p.Projects {
		r, ok := itemRank[e.ID]
		if !ok {
			continue
		}
		projs = append(projs, ranked{r, typst.Entry{Title: profile.Pick(lang, e.Name, e.NameEN, e.NameTR), Subtitle: strings.Join(e.Tech, ", "), Dates: dateSpan(e.Start, e.End, lang), Meta: e.URL, Bullets: byItem[e.ID]}})
	}
	for i := 1; i < len(projs); i++ { // insertion sort by rank (tiny list)
		for j := i; j > 0 && projs[j].rank < projs[j-1].rank; j-- {
			projs[j], projs[j-1] = projs[j-1], projs[j]
		}
	}
	var prj typst.Section
	prj.Heading = h.Projects
	for _, r := range projs {
		prj.Entries = append(prj.Entries, r.entry)
	}

	var skills typst.Section
	skills.Heading = h.Skills
	if p.SkillCount() > 0 {
		emph := map[string]int{}
		for i, id := range app.Selection.Skills {
			emph[id] = i
		}
		for _, g := range p.Skills {
			var first, rest []string
			for _, s := range g.Items {
				name := profile.Pick(lang, s.Name, s.NameEN, s.NameTR)
				if _, ok := emph[s.ID]; ok {
					first = append(first, name)
				} else {
					rest = append(rest, name)
				}
			}
			// Emphasised skills keep the model's relevance order.
			sortByRank(first, g, emph, lang)
			names := append(first, rest...)
			if len(names) > 0 {
				skills.Lines = append(skills.Lines, typst.Line{Label: skillGroupLabelFor(g, lang), Text: strings.Join(names, ", ")})
			}
		}
	}

	var langs typst.Section
	langs.Heading = h.Languages
	if len(p.Languages) > 0 {
		var parts []string
		for _, l := range p.Languages {
			parts = append(parts, languageLine(l, lang))
		}
		langs.Lines = []typst.Line{{Text: strings.Join(parts, ", ")}}
	}

	var certs typst.Section
	certs.Heading = h.Certifications
	selected := map[string]bool{}
	for _, id := range app.Selection.FactIDs {
		selected[id] = true
	}
	for _, c := range p.Certifications {
		if selected[c.ID] {
			certs.Entries = append(certs.Entries, typst.Entry{Title: profile.Pick(lang, c.Name, c.NameEN, c.NameTR), Subtitle: c.Issuer, Dates: fmtDate(c.Date)})
		}
	}

	// Licences are always printed: postings often require them outright
	// (driving class, nursing licence, SMMM), so dropping one costs more
	// than the line it takes.
	var lics typst.Section
	lics.Heading = h.Licences
	for _, l := range p.Licences {
		lics.Entries = append(lics.Entries, typst.Entry{Title: licenceTitle(l, lang), Subtitle: l.Issuer, Dates: licenceDates(l, lang)})
	}

	order := []typst.Section{exp, edu, lics, certs, skills, langs, prj}
	if student {
		order = []typst.Section{edu, exp, prj, skills, langs, certs, lics}
	}
	for _, sec := range order {
		if len(sec.Entries) > 0 || len(sec.Lines) > 0 || sec.Text != "" {
			cv.Sections = append(cv.Sections, sec)
		}
	}
	return cv
}

// licenceTitle is "Sürücü belgesi (B)" / "Driving licence (Class B)".
func licenceTitle(l profile.Licence, lang string) string {
	name := profile.Pick(lang, l.Name, l.NameEN, l.NameTR)
	if l.Class == "" {
		return name
	}
	if lang == "tr" {
		return name + " (" + l.ClassCode() + ")"
	}
	return name + " (Class " + l.ClassCode() + ")"
}

// licenceDates is the issue date, plus the expiry when there is one.
func licenceDates(l profile.Licence, lang string) string {
	d := fmtDate(l.Date)
	if l.Expires == "" {
		return d
	}
	until := "valid until " + fmtDate(l.Expires)
	if lang == "tr" {
		until = fmtDate(l.Expires) + " tarihine kadar geçerli"
	}
	return joinNonEmpty(" · ", d, until)
}

func sortByRank(names []string, g profile.SkillGroup, rank map[string]int, lang string) {
	pos := map[string]int{}
	for _, s := range g.Items {
		if r, ok := rank[s.ID]; ok {
			pos[profile.Pick(lang, s.Name, s.NameEN, s.NameTR)] = r
		}
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && pos[names[j]] < pos[names[j-1]]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

func contactLine(p *profile.Profile) []typst.Contact {
	b := p.Basics
	var out []typst.Contact
	if b.Email != "" {
		out = append(out, typst.Contact{Text: b.Email, URL: "mailto:" + b.Email})
	}
	if b.Phone != "" {
		out = append(out, typst.Contact{Text: b.Phone})
	}
	if b.City != "" {
		out = append(out, typst.Contact{Text: b.City})
	}
	for _, l := range b.Links {
		if l.URL == "" {
			continue
		}
		text := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(l.URL, "https://"), "http://"), "/")
		text = strings.TrimPrefix(text, "www.")
		out = append(out, typst.Contact{Text: shownURL(text), URL: l.URL})
	}
	return out
}

// dateSpan formats "2025-07".."2025-09" as "07/2025 – 09/2025" (consistent
// MM/YYYY, which parsers read well); an empty end reads "Present"/"Devam ediyor".
func dateSpan(start, end, lang string) string {
	s, e := fmtDate(start), fmtDate(end)
	if end == "" || strings.EqualFold(end, "present") {
		e = "Present"
		if lang == "tr" {
			e = "Devam ediyor"
		}
	}
	switch {
	case s == "" && (end == "" || e == ""):
		return ""
	case s == "":
		return e
	case s == e:
		return s
	}
	return s + " – " + e
}

func fmtDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if t, ok := parseYM(s); ok {
		return fmt.Sprintf("%02d/%d", t.month, t.year)
	}
	return s
}

// degreeLabelFor returns the picked degree; the built-in English mapping of
// Turkish degree names only applies when the user gave no variant.
func degreeLabelFor(picked, base string, variant bool, lang string) string {
	if variant {
		return picked
	}
	return degreeLabel(base, lang)
}

// skillGroupLabelFor picks the group label: an explicit variant wins over the
// built-in translation of common Turkish group names.
func skillGroupLabelFor(g profile.SkillGroup, lang string) string {
	if v := profile.Pick(lang, g.Name, g.NameEN, g.NameTR); v != g.Name {
		return v
	}
	return skillGroupLabel(g.Name, lang)
}

func degreeLabel(d, lang string) string {
	if lang == "tr" || d == "" {
		return d
	}
	switch textnorm.Fold(d) {
	case "lisans":
		return "Bachelor's"
	case "lise":
		return "High School"
	case "yuksek lisans":
		return "Master's"
	case "doktora":
		return "PhD"
	case "onlisans", "on lisans":
		return "Associate"
	}
	return d
}

func experienceType(t, lang string) string {
	if t == "" {
		return ""
	}
	tr := map[string]string{"internship": "Staj", "part_time": "Yarı zamanlı", "full_time": "Tam zamanlı", "freelance": "Serbest", "volunteer": "Gönüllü",
		"apprenticeship": "Çıraklık", "seasonal": "Sezonluk", "self_employed": "Serbest meslek"}
	en := map[string]string{"internship": "Internship", "part_time": "Part-time", "full_time": "Full-time", "freelance": "Freelance", "volunteer": "Volunteer",
		"apprenticeship": "Apprenticeship", "seasonal": "Seasonal", "self_employed": "Self-employed"}
	if lang == "tr" {
		return tr[t]
	}
	return en[t]
}

func skillGroupLabel(name, lang string) string {
	if lang == "tr" {
		return name
	}
	switch textnorm.Fold(name) {
	case "diller": // Go and Python, or German and Arabic
		return "Languages"
	case "programlama dilleri":
		return "Programming Languages"
	case "araclar":
		return "Tools"
	case "cerceveler", "kutuphaneler", "cerceveler ve kutuphaneler":
		return "Frameworks & Libraries"
	case "veritabanlari", "veri tabanlari":
		return "Databases"
	case "diger":
		return "Other"
	case "araclar ve alanlar":
		return "Tools & Areas"
	case "yetkinlikler", "mesleki yetkinlikler", "mesleki beceriler":
		return "Professional Skills"
	case "programlar", "yazilimlar", "bilgisayar becerileri":
		return "Software"
	case "ekipmanlar", "cihazlar":
		return "Equipment"
	case "kisisel beceriler", "sosyal beceriler":
		return "Soft Skills"
	}
	return name
}

func languageLine(l profile.Language, lang string) string {
	name := profile.LanguageName(l.Language, lang)
	level := l.Level
	if strings.EqualFold(level, "native") {
		level = "Native"
		if lang == "tr" {
			level = "Ana dil"
		}
	}
	if level == "" {
		return name
	}
	return name + " (" + level + ")"
}
