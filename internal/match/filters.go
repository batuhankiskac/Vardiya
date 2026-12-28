// Package match scores postings against the master profile in three stages:
// hard filters in code (eligibility from preferences and extracted
// requirements), a free local prefilter (embeddings or BM25 keyword overlap)
// and an LLM rubric rerank for the best candidates only.
//
// Invariants:
//   - "Unknown never excludes": a filter fails only on explicit, parsed
//     evidence. A missing or unparseable field is recorded as unknown.
//   - The final 0-100 score is computed in code from the rubric rows; the
//     model never states a number.
//   - Profile facts are cited by ID; an unknown ID in a model answer is
//     discarded, and a "met" without any valid fact is downgraded.
package match

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Filter names (model.FilterOutcome.Filter).
const (
	FilterEmployment = "employment_type"
	FilterLocation   = "location"
	FilterRole       = "role_category"
	FilterClassYear  = "class_year"
	FilterGraduation = "graduation"
	FilterLanguage   = "language"
	FilterGPA        = "gpa"
	FilterDeadline   = "deadline"
	FilterSeniority  = "seniority"
)

type verdict int

const (
	pass verdict = iota
	fail
	unknown
)

// HardFilters decides eligibility from the profile preferences and the
// job's (extracted) fields. It never calls an LLM.
func HardFilters(p *profile.Profile, j model.Job, now time.Time) model.HardFilterResult {
	res := model.HardFilterResult{Passed: true, Failed: []model.FilterOutcome{}, Unknown: []model.FilterOutcome{}}
	record := func(name string, v verdict, detail string) {
		switch v {
		case fail:
			res.Failed = append(res.Failed, model.FilterOutcome{Filter: name, Detail: detail})
			res.Passed = false
		case unknown:
			res.Unknown = append(res.Unknown, model.FilterOutcome{Filter: name, Detail: detail})
		}
	}
	{
		v, d := checkEmployment(p, j)
		record(FilterEmployment, v, d)
	}
	{
		v, d := checkSeniority(p, j, now)
		record(FilterSeniority, v, d)
	}
	{
		v, d := checkRole(p, j)
		record(FilterRole, v, d)
	}
	{
		v, d := checkLocation(p, j)
		record(FilterLocation, v, d)
	}
	{
		v, d := checkClassYear(p, j, now)
		record(FilterClassYear, v, d)
	}
	{
		v, d := checkGraduation(p, j, now)
		record(FilterGraduation, v, d)
	}
	{
		v, d := checkLanguages(p, j)
		record(FilterLanguage, v, d)
	}
	{
		v, d := checkGPA(p, j, now)
		record(FilterGPA, v, d)
	}
	{
		v, d := checkDeadline(j, now)
		record(FilterDeadline, v, d)
	}
	return res
}

// The check functions return (verdict, detail) so record can take them
// directly as a two-value call.

func checkEmployment(p *profile.Profile, j model.Job) (verdict, string) {
	want := p.Preferences.WantedEmployment()
	if len(want) == 0 {
		return pass, ""
	}
	if j.EmploymentType == "" || j.EmploymentType == model.EmploymentUnknown {
		return unknown, i18n.L("match.filter.employmentUnknown")
	}
	for _, w := range want {
		if w == string(j.EmploymentType) {
			return pass, ""
		}
	}
	return fail, i18n.L("match.filter.employmentFail", i18n.L(i18n.KeyEmployment(string(j.EmploymentType))))
}

// legacySeniority maps seniority values stored before v0.8 to the closed set.
var legacySeniority = map[string]string{"staff": "senior", "principal": "senior"}

// checkSeniority passes a posting whose seniority is one of the profile's
// wanted levels (profile.WantedSeniority: explicit choice, else a default per
// career stage). Unknown seniority passes ("unknown never excludes").
func checkSeniority(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	sen := j.Seniority
	if v, ok := legacySeniority[sen]; ok {
		sen = v
	}
	if !slices.Contains(contract.SeniorityLevels, sen) {
		return pass, ""
	}
	for _, w := range p.WantedSeniority(now) {
		if w == sen {
			return pass, ""
		}
	}
	return fail, i18n.L("match.filter.seniorityFail", i18n.L(i18n.KeySeniority(sen)))
}

func checkRole(p *profile.Profile, j model.Job) (verdict, string) {
	want := p.Preferences.WantedRoles()
	if len(want) == 0 {
		return pass, ""
	}
	if j.RoleCategory == "" || j.RoleCategory == "other" {
		return unknown, i18n.L("match.filter.roleUnknown")
	}
	for _, w := range want {
		if w == j.RoleCategory {
			return pass, ""
		}
	}
	name := j.RoleCategory
	if k := i18n.KeyRole(name); i18n.Has(k) {
		name = i18n.L(k)
	}
	return fail, i18n.L("match.filter.roleFail", name)
}

// reOrRemote (folded): remote work is a choice, as in "İstanbul / Remote". "İstanbul
// (Uzaktan)" is a remote job of an employer there.
var reOrRemote = regexp.MustCompile(`(?:[/;|]|\b(?:or|veya|ya da|oder))\s*(?:fully )?` + remoteWord + `|` + remoteWord + `\s*(?:[/;|]|(?:or|veya|ya da|oder|is possible|possible|optional|moglich|mumkun|opsiyonel|imkan\w*)\b)`)

const remoteWord = `\b(?:remote|uzaktan|evden|home ?office|wfh)\b`

// remoteOrThere: "İstanbul / Remote" can be done in that city. A user who set the job to
// remote knows better.
func remoteOrThere(p *profile.Profile, j model.Job) bool {
	if j.FieldSrc["remote"] == store.SrcUser || j.FieldSrc["city"] == store.SrcUser || !reOrRemote.MatchString(textnorm.Fold(j.LocationText)) {
		return false
	}
	if j.City != "" {
		return true
	}
	// "Kassel / Remote": a wanted place the app's list does not have.
	hay := textnorm.Key(j.LocationText)
	for _, c := range p.Preferences.Cities {
		if contract.WholeCountry(c, p.Basics.Country) != "" {
			continue
		}
		for _, part := range contract.PartsOf(c) {
			if sure, _ := contract.InPart(part, "", hay, j.Country); sure {
				return true
			}
		}
		for _, k := range contract.PlaceKeys(c, p.Basics.Country) {
			if strings.Contains(" "+hay+" ", " "+k+" ") {
				return true
			}
		}
	}
	return false
}

func checkLocation(p *profile.Profile, j model.Job) (verdict, string) {
	cities := p.Preferences.Cities
	if len(cities) == 0 {
		return pass, ""
	}
	remote := j.Remote == model.RemoteRemote && (p.Preferences.RemoteOK || !remoteOrThere(p, j))
	if remote {
		if !p.Preferences.RemoteOK {
			return fail, i18n.L("match.filter.remoteOff")
		}
		if !remoteRestrictedAbroad(j, p.Basics.Country) {
			return pass, ""
		}
	}
	hay := textnorm.Key(j.City + " " + j.LocationText)
	if j.FieldSrc["city"] == store.SrcUser {
		hay = textnorm.Key(j.City) // corrected
	} else if remote {
		hay = textnorm.Key(j.LocationText) // restricted abroad: only what the posting says
	}
	whole := false
	for _, c := range cities {
		if cc := contract.WholeCountry(c, p.Basics.Country); cc != "" {
			if whole = true; j.Country == cc {
				return pass, ""
			}
		}
		for _, part := range contract.PartsOf(c) {
			if sure, _ := contract.InPart(part, j.City, hay, j.Country); sure {
				return pass, ""
			}
		}
		for _, k := range contract.PlaceKeys(c, p.Basics.Country) {
			if strings.Contains(" "+hay+" ", " "+k+" ") {
				return pass, "" // also remote work tied to a wanted city abroad
			}
		}
	}
	if remote {
		return fail, i18n.L("match.filter.remoteAbroad", j.Country)
	}
	if j.City == "" && otherCountry(cities, p.Basics.Country, j) {
		return fail, i18n.L("match.filter.cityFail", cmp.Or(j.LocationText, j.Country))
	}
	if j.City == "" || whole && j.Country == "" || slices.Contains(model.Nationwide, textnorm.Key(j.City)) && !abroad(j, p.Basics.Country) {
		return unknown, i18n.L("match.filter.cityUnknown")
	}
	for _, c := range cities { // "Perth, UK" may be in the Scotland the user wants
		for _, part := range contract.PartsOf(c) {
			if _, maybe := contract.InPart(part, j.City, hay, j.Country); maybe {
				return unknown, i18n.L("match.filter.cityUnknown")
			}
		}
	}
	return fail, i18n.L("match.filter.cityFail", j.City)
}

// otherCountry reports a posting in a country none of the wanted cities is in:
// its own city ("Stuttgart, Germany") need not be a known one then.
func otherCountry(cities []string, home string, j model.Job) bool {
	for _, c := range cities {
		if country := contract.PlaceCountry(c, home); country == "" || !remoteRestrictedAbroad(j, country) {
			return false
		}
	}
	return true
}

// abroad reports a posting in another country than the profile's.
func abroad(j model.Job, home string) bool {
	return j.Country != "" && model.HomeCountryOr(j.Country) != model.HomeCountryOr(home)
}

// timezoneRemoteRe marks remote postings phrased by time zone rather than a
// country ("UTC+0 to +3"): open beyond one country. The words come from
// model.RemoteTimezoneTerms, the same list the store's "remote" place filter
// builds its SQL clause from, so the two sides of the rule cannot drift.
var timezoneRemoteRe = func() *regexp.Regexp {
	terms := model.RemoteTimezoneTerms()
	for i, t := range terms {
		terms[i] = regexp.QuoteMeta(t)
	}
	return regexp.MustCompile(`\b(` + strings.Join(terms, "|") + `)\b`)
}()

// remoteRestrictedAbroad reports a remote posting whose location names a
// single foreign country ("Remote · India", "Remote - US"). Such roles almost
// always require residence there, so they should not be ranked for a user
// living elsewhere (a live autopilot run scored an India-only intern at 80).
// home is the profile's ISO-2 country ("" = TR); the terms that make a
// posting "open" come from model.RemoteOpenTerms and model.RemoteTimezoneTerms
// (shared with the store's "remote" place filter).
func remoteRestrictedAbroad(j model.Job, home string) bool {
	home = model.HomeCountryOr(home)
	if !abroad(j, home) {
		return false
	}
	loc := " " + textnorm.Key(j.LocationText) + " "
	for _, t := range model.RemoteOpenTerms(home) {
		if strings.Contains(loc, " "+t+" ") {
			return false
		}
	}
	return !timezoneRemoteRe.MatchString(textnorm.Fold(j.LocationText))
}

var (
	classNumRe = regexp.MustCompile(`((?:\d+\s*\.?\s*(?:-|/|,|&|ve|veya|ya da)?\s*)+)\.?\s*sinif(\s*(?:ve|ya da)\s*(?:uzeri|ustu|ustu|sonrasi))?`)
	classRange = regexp.MustCompile(`(\d)\s*\.?\s*(?:sinif\S*\s+)?(?:ila|ile)\s+(\d)`)
	// "son 2 sınıf", "son iki sınıf", "penultimate or final year"
	lastYears = regexp.MustCompile(`\bson\s+(\d|iki|uc)\s+sinif\S*|\bpenultimate\b`)
	// "lisans veya yüksek lisans" (with "yüksek lisans" read as "master")
	undergradToo = regexp.MustCompile(`\b(?:lisans|universite|bachelor\S*|undergraduate\S*|bsc)(?:\s+(?:ogrenci|student|degree)\S*)?\s*(?:,|/|&|\(|\b(?:veya|ya da|ve|or|and)\b)|(?:,|/|&|\b(?:veya|ya da|ve|or|and))\s*(?:lisans\b|bachelor|undergraduate|bsc\b)`)
	// "en az 3. sınıf", "3. sınıf öğrencisi ve üzeri", "3. sınıftan itibaren", "3. sınıfı tamamlamış"
	classOpenEnd = regexp.MustCompile(`(?:en az|minimum|min\.?)\s+\d\s*\.?\s*sinif|sinif\S*(?:\s+ogrenci\S*)?\s+(?:(?:ve|veya|ya da)\s+)?(?:uzeri|ustu|sonrasi|itibaren)|sinif\S*\s+(?:tamamla|bitir)`)
	classExcept  = regexp.MustCompile(`\b(?:haric|disinda|olmayan|except|excluding|not open to)\b`)
	classAll     = regexp.MustCompile(`\b(?:tum|butun|her|all|any)\b`)
	// classGroup: "tüm sınıflar", not "her gün ofise gelebilen"
	classGroup  = regexp.MustCompile(`\b(?:tum|butun|her|all|any)\s+(?:\S+\s+){0,2}?(?:sinif|ogrenci|class|year|student|lisans|universite|undergrad)`)
	classOpen   = regexp.MustCompile(classAll.String() + `|lisans|universite|bachelor|undergrad|ogrenci|student`) // who may apply
	classPrefer = regexp.MustCompile(`\btercih|\bprefer`)
	classClause = regexp.MustCompile(`[,;()]`)
	classRemark = regexp.MustCompile(`\([^()\d]*\)|\byurt (?:icinde (?:veya|ya da|ve) yurt )?disinda\b`)
	classUpTo   = regexp.MustCompile(`(?:en fazla|en cok|maksimum|max\.?)\s+\d\s*\.?\s*sinif|\d\s*\.?\s*sinifa kadar`)
	postgradMay = regexp.MustCompile(`(?:yuksek lisans|master|doktora)\S*(?:\s+ogrenci\S*)?\s+d[ae]\b|\bmay also apply|\b(?:can|could) also apply|also (?:open|welcome)`)
	digitRe     = regexp.MustCompile(`\d+`)
	yearRe      = regexp.MustCompile(`\b(20\d\d)\b`)
	postgradReq = regexp.MustCompile(`yuksek lisans|master|msc|doktora|phd`)
	// "2027 ve sonrası" and "en geç 2027" name one end of the window only.
	gradOpenEnd   = regexp.MustCompile(`en erken|\bustu\b|no earlier than|not before|sonra(si(nda|ndan)?)?\b|uzeri|itibaren|(or|and) (later|after)\b|onwards?\b|and beyond|\bafter\b|\bfrom 20\d\d$|20\d\d\s*\+`)
	gradNotBefore = regexp.MustCompile(`not before|no earlier than`)
	gradNotAfter  = regexp.MustCompile(`not (?:after|later than)`)
	gradOpenStart = regexp.MustCompile(`not (?:after|later than)|once(si)?\b|en gec|kadar\b|itibari|or earlier|\bbefore\b|\bby\b|no later than`)
	finalYearReq  = regexp.MustCompile(`son sinif|final year|final-year`)
)

// ParseClassYears extracts the eligible class years from a requirement such
// as "3-4. sınıf", "3. sınıf ve üzeri", "son sınıf". ok is false when
// nothing could be understood. final means "final-year students".
func ParseClassYears(s string) (years map[int]bool, final, postgrad, ok bool) {
	f := strings.NewReplacer("–", "-", "—", "-").Replace(textnorm.Fold(s))
	f = classRange.ReplaceAllString(f, "$1-$2")
	f = lastYears.ReplaceAllString(f, " ") // depends on the programme, see checkClassYear
	years = map[int]bool{}
	prefLast, prefMaster := false, false
	if classPrefer.MatchString(f) { // "tüm sınıflar, tercihen 3. ve 4. sınıf": the others may apply too
		// What follows may go on with the list: "tercihen 3, 4. sınıf". It may also name
		// others who can apply: "4. sınıf (tercihen), 3. sınıf". Then nobody is out.
		clauses := classClause.Split(f, -1)
		i := slices.IndexFunc(clauses, classPrefer.MatchString)
		f = strings.Join(clauses[:i], ",")
		rest := classPrefer.ReplaceAllString(strings.Join(clauses[i:], ","), " ")
		first, firstLast, firstMaster, named := ParseClassYears(f)
		inside := "" // "3. veya 4. sınıf (tercihen son sınıf)" only narrows the group
		if named {
			inside, rest = clauses[i], strings.Join(clauses[i+1:], ",")
		}
		if classGroup.MatchString(rest) || classGroup.MatchString(inside) {
			return nil, false, false, false
		}
		// Who is preferred is not out: "3. sınıf, son sınıf tercih sebebidir".
		more, prefersLast, prefersMaster, _ := ParseClassYears(classPrefer.ReplaceAllString(inside, " "))
		for y := range more {
			if !first[y] {
				return nil, false, false, false
			}
		}
		prefLast, prefMaster = prefersLast, prefersMaster
		if more, last, master, ok := ParseClassYears(rest); ok {
			for y := range more {
				if !first[y] {
					return nil, false, false, false
				}
			}
			if last && !firstLast || master && !firstMaster {
				return nil, false, false, false
			}
		}
	}
	if classExcept.MatchString(f) { // "(hazırlık hariç)", ", askerlikle ilişiği olmayan" say nothing of a year
		f = classRemark.ReplaceAllString(f, " ")
		open, all := false, false
		f = strings.Join(slices.DeleteFunc(langList.Split(f, -1), func(s string) bool {
			del := classExcept.MatchString(s) && !digitRe.MatchString(s)
			open = open || del && classOpen.MatchString(s)
			all = all || del && classAll.MatchString(s)
			return del
		}), ",")
		// "hazırlık hariç tüm lisans öğrencileri, yüksek lisans": the part left out may
		// name who can apply. Years beside it say so themselves.
		if all || open && !classNumRe.MatchString(f) && !finalYearReq.MatchString(f) {
			return nil, false, false, false
		}
	}
	if classExcept.MatchString(f) {
		return nil, false, false, false // "1. sınıf öğrencileri hariç" names who may not
	}
	if strings.Contains(f, "mezun") && !strings.Contains(f, "sinif") {
		return nil, false, false, false
	}
	for _, m := range classNumRe.FindAllStringSubmatch(f, -1) {
		digits := digitRe.FindAllString(m[1], -1)
		var ns []int
		for _, d := range digits {
			n, _ := strconv.Atoi(d)
			if n > 7 && n <= 12 { // "12. sınıf" is a school grade
				return nil, false, false, false
			}
			if n >= 1 && n <= 7 {
				ns = append(ns, n)
			}
		}
		if len(ns) == 0 {
			continue
		}
		switch {
		case len(ns) == 1 && len(digitRe.FindAllString(f, -1)) == 1 && classUpTo.MatchString(f): // "en fazla 3. sınıf"
			for n := 1; n <= ns[0]; n++ {
				years[n] = true
			}
		case m[2] != "" || len(ns) == 1 && classOpenEnd.MatchString(f): // "3. sınıf ve üzeri"
			for n := ns[0]; n <= 7; n++ {
				years[n] = true
			}
		case len(ns) == 2 && strings.Contains(m[1], "-"):
			for n := ns[0]; n <= ns[1]; n++ {
				years[n] = true
			}
		default:
			for _, n := range ns {
				years[n] = true
			}
		}
	}
	final = finalYearReq.MatchString(f)
	postgrad = postgradReq.MatchString(f)
	if g := strings.NewReplacer("yuksek lisans", "master", "lisans ustu", "master").Replace(f); postgrad && len(years) == 0 && !final && undergradToo.MatchString(g) {
		postgrad = false // open to undergraduates of any year
	}
	if len(years) == 0 && !final && postgradMay.MatchString(f) {
		postgrad = false // they may apply as well
	}
	if ok = len(years) > 0 || final || postgrad; ok {
		final, postgrad = final || prefLast, postgrad || prefMaster
	}
	// "3. sınıf veya yeni mezun": graduates are eligible too, so class year
	// cannot exclude a graduate; it still excludes a 1st-year student only
	// if the text lists years explicitly. Keep the plain reading.
	return years, final, postgrad, ok
}

// studentOnly is the pass verdict for student requirements (class year,
// graduation window, GPA) when the profile is not in student mode: they are
// skipped, never a failure, for experienced job seekers.
func studentOnly(p *profile.Profile, now time.Time) bool { return !p.StudentMode(now) }

// anyStudy checks each study under way: one that fits is enough, and an unknown one
// excludes nobody.
func anyStudy(p *profile.Profile, now time.Time, check func(*profile.Profile) (verdict, string)) (v verdict, why string) {
	if studentOnly(p, now) {
		return pass, ""
	}
	v = fail
	for i, s := range profile.Studies(p, now) {
		got, text := check(s)
		if got == pass {
			return pass, ""
		}
		if i == 0 || got == unknown && v == fail {
			v, why = got, text
		}
	}
	return v, why
}

func checkClassYear(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	return anyStudy(p, now, func(p *profile.Profile) (verdict, string) { return classYearFits(p, j, now) })
}

func classYearFits(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	req := j.Requirements.ClassYears
	if req == "" {
		return unknown, i18n.L("match.filter.classUnknown")
	}
	years, final, postgrad, ok := ParseClassYears(req)
	last := 0
	if m := lastYears.FindStringSubmatch(textnorm.Fold(req)); m != nil {
		if last, _ = strconv.Atoi(m[1]); last == 0 {
			last = map[string]int{"": 2, "iki": 2, "uc": 3}[m[1]]
		}
	}
	if !ok && (last == 0 || classExcept.MatchString(textnorm.Fold(req))) {
		return unknown, i18n.L("match.filter.classUnparsed", req)
	}
	cy, student := profile.ClassYearAt(p, now)
	if postgrad && profile.HasPostgrad(p) {
		return pass, ""
	}
	if last > 0 && student {
		if cy > profile.ProgramYears(p, now)-last {
			return pass, ""
		}
		if len(years) == 0 && !final {
			return fail, i18n.L("match.filter.classFail", req, cy)
		}
	}
	if postgrad && len(years) == 0 && !final {
		return fail, i18n.L("match.filter.postgrad")
	}
	if !student {
		return unknown, i18n.L("match.filter.noClassInfo")
	}
	if final {
		if cy >= profile.ProgramYears(p, now) {
			return pass, ""
		}
		if len(years) == 0 {
			return fail, i18n.L("match.filter.finalYear", cy)
		}
	}
	if len(years) == 0 || years[cy] {
		return pass, ""
	}
	if e, _ := profile.CurrentEducation(p, now); years[7] && profile.IsPostgrad(e.Degree) {
		return pass, "" // "3. sınıf ve üzeri" counts the years of a first degree
	}
	return fail, i18n.L("match.filter.classFail", req, cy)
}

func checkGraduation(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	return anyStudy(p, now, func(p *profile.Profile) (verdict, string) { return graduationFits(p, j, now) })
}

func graduationFits(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	req := j.Requirements.GraduationWindow
	if req == "" {
		return unknown, i18n.L("match.filter.gradUnknown")
	}
	var ys []int
	for _, m := range yearRe.FindAllString(req, -1) {
		n, _ := strconv.Atoi(m)
		ys = append(ys, n)
	}
	if len(ys) == 0 {
		return unknown, i18n.L("match.filter.gradUnparsed", req)
	}
	lo, hi := ys[0], ys[0]
	for _, y := range ys {
		lo, hi = min(lo, y), max(hi, y)
	}
	f := textnorm.Fold(req)
	openEnd, openStart := gradOpenEnd.MatchString(gradNotAfter.ReplaceAllString(f, "")), gradOpenStart.MatchString(gradNotBefore.ReplaceAllString(f, ""))
	// "after December 2025 and by June 2027" names both ends.
	if both := openEnd && openStart && lo < hi; !both {
		if openEnd {
			hi = math.MaxInt
		}
		if openStart {
			lo = 0
		}
	}
	years := profile.EarlierDegreeYears(p)
	gy, ok := profile.GraduationYear(p, now)
	if ok {
		years = append(years, gy)
	}
	for _, y := range years {
		if y >= lo && y <= hi {
			return pass, ""
		}
	}
	if !ok {
		return unknown, i18n.L("match.filter.noGradYear")
	}
	return fail, i18n.L("match.filter.gradFail", req, gy)
}

// canonical language keys by folded name.
var langKeys = map[string]string{
	"ingilizce": "en", "english": "en", "turkce": "tr", "turkish": "tr", "almanca": "de", "german": "de",
	"fransizca": "fr", "french": "fr", "ispanyolca": "es", "spanish": "es", "italyanca": "it", "italian": "it",
	"rusca": "ru", "russian": "ru", "arapca": "ar", "arabic": "ar", "japonca": "ja", "japanese": "ja",
	"cince": "zh", "chinese": "zh", "felemenkce": "nl", "hollandaca": "nl", "dutch": "nl", "deutsch": "de", "mandarin": "zh", "portekizce": "pt", "portuguese": "pt",
}

// levelWords maps level wording in postings to a CEFR rank.
var levelWords = []struct {
	words []string
	rank  int
}{
	{[]string{"anadil", "native", "mother tongue"}, 7},
	{[]string{"c2", "mukemmel", "proficient"}, 6},
	{[]string{"c1", "ileri", "advanced", "akici", "fluent"}, 5},
	{[]string{"b2", "iyi", "good", "upper"}, 4},
	{[]string{"b1", "orta", "intermediate", "working"}, 3},
	{[]string{"a2", "temel", "basic", "elementary"}, 2},
	{[]string{"a1", "baslangic", "beginner"}, 1},
}

// langsIn returns the languages named in s.
func langsIn(s string) []string {
	var out []string
	for _, w := range strings.Fields(textnorm.Key(s)) {
		if k, ok := langKeys[w]; ok {
			out = append(out, k)
		}
	}
	return out
}

func langKey(s string) string {
	if l := langsIn(s); len(l) > 0 {
		return l[0]
	}
	return ""
}

// homeLangs is the language of a country (other than Turkey, whose language
// is never held against anybody).
var homeLangs = map[string]string{"GB": "en", "IE": "en", "US": "en", "CA": "en", "AU": "en", "NZ": "en", "DE": "de", "AT": "de",
	"FR": "fr", "ES": "es", "IT": "it", "NL": "nl", "PT": "pt", "RU": "ru", "JP": "ja"}

// levelPatterns are the patterns of levelWords, which are tried on every job.
var levelPatterns = func() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, lw := range levelWords {
		out = append(out, regexp.MustCompile(`\b(?:`+strings.Join(lw.words, "|")+`)\b`))
	}
	return out
}()

// SpeaksAt reports whether the languages of the profile reach the levels a skill of a
// posting asks for ("Fluent English, basic German"). It reads them as the filter does, but
// allows no level less: this is said about the user. A level the profile leaves open counts.
func SpeaksAt(p *profile.Profile, term string) bool {
	f := levelSpan.ReplaceAllString(textnorm.Fold(term), "$1")
	parts, known, own := langAnd.Split(f, -1), []string{}, false
	asks, word := map[string]bool{}, ""
	for _, w := range strings.Fields(textnorm.Key(f)) {
		if _, name, ok := textnorm.SpokenLanguage(w); ok {
			asks[name] = true
			word = w
		}
	}
	// "English and advanced Excel": the level is that of the other skill.
	if own := slices.DeleteFunc(slices.Clone(parts), ofOtherSkill); len(own) > 0 && len(own) < len(parts) {
		parts, f = own, strings.Join(own, ", ")
	}
	// "Fluent written and spoken Korean": the level is that of the one language. In
	// "basic Korean and advanced Excel" each has its own.
	if len(asks) == 1 && langModes.MatchString(f) && slices.ContainsFunc(parts, func(p string) bool {
		return strings.Contains(" "+textnorm.Key(p)+" ", " "+word+" ") && levelRank(p) == 0
	}) {
		parts = []string{f}
	}
	for _, part := range parts {
		in, others := len(langsIn(part)) > 0, false
		for _, w := range strings.Fields(textnorm.Key(part)) {
			_, asked, ok := textnorm.SpokenLanguage(w)
			if !ok || langKeys[w] != "" || in && langAlt.MatchString(part) { // "English or Korean": one is enough
				continue
			}
			// A language the filter does not know.
			others, own = true, true
			need := levelRank(part)
			for _, l := range p.Languages {
				_, has, _ := textnorm.SpokenLanguage(l.Language)
				if r := profile.LanguageRank(l.Level); has == asked && r > 0 && r < need {
					return false
				}
			}
		}
		if in || !others {
			known = append(known, part)
		}
	}
	if own {
		f = strings.Join(known, ", ")
	}
	if len(langsIn(f)) == 0 {
		return true
	}
	v, _ := languagesFit(p, model.Job{Requirements: model.Requirements{Languages: []string{f}}}, 1)
	return v != fail
}

var langModes = regexp.MustCompile(`\b(?:written|spoken|oral|verbal|reading|writing|speaking|yazili|sozlu|okuma|yazma|konusma)\b`)

// otherSkill names things that have a level of their own. Only these: said wrongly of the
// user, "fluent" would be a claim, so in doubt a level belongs to the language.
var otherSkill = regexp.MustCompile(`\b(?:excel|word|powerpoint|outlook|office|google|windows|linux|sql|python|java|javascript|typescript|golang|php|html|css|react|git|docker|kubernetes|sap|erp|crm|logo|mikro|netsis|luca|autocad|solidworks|catia|revit|matlab|photoshop|illustrator|indesign|figma|canva|jira|tableau|power bi|bilgisayar|computers?|muhasebe|accounting)\b`)

// ofOtherSkill reports a part with a level that is that of another skill.
func ofOtherSkill(part string) bool {
	return levelRank(part) > 0 && otherSkill.MatchString(part) && !langModes.MatchString(part) && len(langsIn(part)) == 0 &&
		!slices.ContainsFunc(strings.Fields(textnorm.Key(part)), func(w string) bool { _, _, ok := textnorm.SpokenLanguage(w); return ok })
}

func levelRank(f string) int {
	for i, re := range levelPatterns {
		if re.MatchString(f) {
			return levelWords[i].rank
		}
	}
	return 0
}

var (
	langOr   = regexp.MustCompile(`\b(?:veya|ya da|or)\b|/`)
	langList = regexp.MustCompile(`[,;]`)
	langAlt  = regexp.MustCompile(langOr.String() + `|[,;]`)
	langAnd  = regexp.MustCompile(`[,;&]|\s\+\s|\b(?:ve|and|plus)\b`)
	langEach = regexp.MustCompile(langAlt.String() + `|` + langAnd.String())
	// "İngilizce, Almanca, Rusça dillerinden en az biri", "ikinci yabancı dil (Almanca, Rusça)"
	langAny = regexp.MustCompile(`\b(?:ikinci|baska|diger|second|another|other|additional) (?:\S+ ){0,2}(?:dil|language)|\bbir yabanci dil|\ba foreign language|\b(?:gibi|vb|such as|etc)\b|\ben az bir|\bherhangi bir|\bbiri(?:ni|ne|si|sini)?\b|\bat least one\b|\b(?:one|any) of\b`)
	// what is only an advantage excludes nobody
	langNice  = regexp.MustCompile(`tercih|avantaj|\barti(?:dir)?\b|\b(?:a|big) plus\b|\bplus\)?$|\bprefer|nice.to.have|advantage|beneficial|\bideally\b|\boncelik(?:li\S*)?\b|desirable|\basset\b|\bbonus\b|(?:sart|zorunlu|gerekli) degil|\bgerek(?:mez|miyor|memekte\w*)|\baranm(?:az|iyor|amakta\w*)|not (?:required|needed|necessary|mandatory)|\bno (?:knowledge of )?(?:\w+ ){1,2}(?:required|needed|necessary)|\bdesired\b|optional|opsiyonel|not essential|\bogrenmeye (?:istekli|acik|hevesli|hazir)|\bogrenme (?:istegi|hevesi)|(?:willing\w*|eager\w*|ready|readiness|motivat\w+|open) to learn`)
	rePaper   = regexp.MustCompile(`\b(?:sertifika|belge|certificat)`)
	langPaper = regexp.MustCompile(`\([^()]*` + rePaper.String() + `[^()]*\)`)
	// "B2/C1": the lower level is enough
	levelSpan = regexp.MustCompile(`\b([abc][12])\s*(?:/|-|–|veya|or)\s*[abc][12]\b`)
)

func checkLanguages(p *profile.Profile, j model.Job) (verdict, string) { return languagesFit(p, j, 2) }

// languagesFit is checkLanguages; a level that is short levels too low does not fit.
func languagesFit(p *profile.Profile, j model.Job, short int) (verdict, string) {
	if len(j.Requirements.Languages) == 0 {
		return unknown, i18n.L("match.filter.langUnknown")
	}
	if len(p.Languages) == 0 {
		return unknown, i18n.L("match.filter.noLanguages")
	}
	have := map[string]int{}
	for _, l := range p.Languages {
		for _, k := range langsIn(l.Language) {
			have[k] = max(have[k], profile.LanguageRank(l.Level))
		}
	}
	own := homeLangs[model.HomeCountryOr(p.Basics.Country)]
	for _, l := range p.Languages {
		if profile.LanguageRank(l.Level) == 7 {
			own = "" // the user did list the native language
		}
	}
	decided := false
	for _, req := range j.Requirements.Languages {
		f := levelSpan.ReplaceAllString(textnorm.Fold(req), "$1")
		f = langPaper.ReplaceAllStringFunc(f, func(s string) string { // "Almanca C1 (sertifika gerekmez)"
			if len(langsIn(s)) > 0 {
				return s
			}
			rest := slices.DeleteFunc(langList.Split(strings.Trim(s, "()"), -1), rePaper.MatchString)
			return " (" + strings.Join(rest, ",") + ") "
		})
		if langNice.MatchString(f) {
			f = strings.Join(slices.DeleteFunc(langList.Split(f, -1), langNice.MatchString), ",")
		}
		// "Almanca veya İngilizce": one is enough. "Almanca, İngilizce": both.
		anyOf := langAny.MatchString(f)
		either := anyOf || langOr.MatchString(f)
		alts := langAnd.Split(f, -1)
		if anyOf {
			alts = langEach.Split(f, -1)
		} else if either {
			alts = langAlt.Split(f, -1)
		}
		single, lowest := len(langsIn(f)) == 1, 0 // "native/fluent": the lower level is enough
		for _, alt := range alts {
			if r := levelRank(alt); r > 0 && (lowest == 0 || r < lowest) {
				lowest = r
			}
		}
		why, met := "", false
		for _, alt := range alts {
			k := langKey(alt)
			if k == "" {
				continue
			}
			decided = true
			lvl, ok := have[k]
			need := levelRank(alt)
			if single && either {
				need = lowest
			} else if need == 0 && (either || single) {
				need = levelRank(f)
			}
			switch {
			case !ok && k != "tr" && k != own: // the user's own language is rarely listed
				if why == "" {
					why = i18n.L("match.filter.langMissing", req)
				}
			case ok && need > 0 && lvl > 0 && lvl <= need-short:
				why = i18n.L("match.filter.langLow", req)
			default:
				met = true
			}
		}
		if why != "" && !(either && met) {
			return fail, why
		}
	}
	if !decided {
		return unknown, i18n.L("match.filter.langUnparsed")
	}
	return pass, ""
}

func checkGPA(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	if studentOnly(p, now) {
		return pass, ""
	}
	min := j.Requirements.GPAMin
	if min <= 0 {
		return unknown, i18n.L("match.filter.gpaUnknown")
	}
	if min > 4 {
		return unknown, i18n.L("match.filter.gpaScale")
	}
	g := profile.GPA4(p)
	if g == 0 {
		return unknown, i18n.L("match.filter.noGPA")
	}
	if g+1e-9 < min {
		return fail, i18n.L("match.filter.gpaFail", min, g)
	}
	return pass, ""
}

func checkDeadline(j model.Job, now time.Time) (verdict, string) {
	if j.UserState.IsApplied() {
		return pass, "" // it was met; the score of an application stays for the statistics
	}
	if j.DeadlineAt == "" {
		return unknown, i18n.L("match.filter.noDeadline")
	}
	t := model.ParseTime(j.DeadlineAt)
	if t.IsZero() {
		return unknown, i18n.L("match.filter.deadlineUnparsed")
	}
	if model.IsDateOnly(t) {
		t = model.EndOfDay(t) // a date without a time is open for the whole day
	}
	if model.DeadlineEnd(t, now.Location()).Before(now) {
		return fail, i18n.L("match.filter.deadlinePassed", i18n.ShortDate(i18n.Current(), t))
	}
	return pass, ""
}
