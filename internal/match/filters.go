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
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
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
	want := p.Preferences.EmploymentTypes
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
	return fail, i18n.L("match.filter.employmentFail", i18n.L("match.employment."+string(j.EmploymentType)))
}

// legacySeniority maps seniority values stored before v0.8 to the closed set.
var legacySeniority = map[string]string{"staff": "senior", "principal": "senior"}

// knownSeniority is the closed set with a "match.seniority.<value>" message;
// a value outside it never fails the filter (see checkSeniority).
var knownSeniority = map[string]bool{
	"intern": true, "junior": true, "mid": true, "senior": true, "lead": true, "manager": true, "director": true,
}

// checkSeniority passes a posting whose seniority is one of the profile's
// wanted levels (profile.WantedSeniority: explicit choice, else a default per
// career stage). Unknown seniority passes ("unknown never excludes").
func checkSeniority(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	sen := j.Seniority
	if v, ok := legacySeniority[sen]; ok {
		sen = v
	}
	if sen == "" || sen == "unknown" {
		return pass, ""
	}
	if !knownSeniority[sen] {
		return pass, ""
	}
	for _, w := range p.WantedSeniority(now) {
		if w == sen {
			return pass, ""
		}
	}
	return fail, i18n.L("match.filter.seniorityFail", i18n.L("match.seniority."+sen))
}

func checkRole(p *profile.Profile, j model.Job) (verdict, string) {
	// Profiles saved before v0.8 may still list the legacy "business".
	want := roles.ExpandLegacy(p.Preferences.RoleCategories)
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
	return fail, i18n.L("match.filter.roleFail", j.RoleCategory)
}

func checkLocation(p *profile.Profile, j model.Job) (verdict, string) {
	cities := p.Preferences.Cities
	if len(cities) == 0 {
		return pass, ""
	}
	if j.Remote == model.RemoteRemote {
		if !p.Preferences.RemoteOK {
			return fail, i18n.L("match.filter.remoteOff")
		}
		if remoteRestrictedAbroad(j, p.Basics.Country) {
			return fail, i18n.L("match.filter.remoteAbroad", j.Country)
		}
		return pass, ""
	}
	hay := textnorm.Key(j.City + " " + j.LocationText)
	if j.FieldSrc["city"] == store.SrcUser {
		hay = textnorm.Key(j.City) // corrected
	}
	for _, c := range cities {
		if k := textnorm.Key(c); k != "" && strings.Contains(" "+hay+" ", " "+k+" ") {
			return pass, ""
		}
	}
	if j.City == "" {
		return unknown, i18n.L("match.filter.cityUnknown")
	}
	return fail, i18n.L("match.filter.cityFail", j.City)
}

// timezoneRemoteRe marks remote postings phrased by time zone rather than a
// country ("UTC+0 to +3"): open beyond one country.
var timezoneRemoteRe = regexp.MustCompile(`\b(utc|gmt|cet|timezone)\b`)

// remoteRestrictedAbroad reports a remote posting whose location names a
// single foreign country ("Remote · India", "Remote - US"). Such roles almost
// always require residence there, so they should not be ranked for a user
// living elsewhere (a live autopilot run scored an India-only intern at 80).
// home is the profile's ISO-2 country ("" = TR); the terms that make a
// posting "open" come from model.RemoteOpenTerms (shared with the store's
// "remote" place filter).
func remoteRestrictedAbroad(j model.Job, home string) bool {
	home = model.HomeCountryOr(home)
	if j.Country == "" || strings.EqualFold(j.Country, home) {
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
	classNumRe = regexp.MustCompile(`((?:\d\s*\.?\s*(?:-|/|,|&|ve|veya|ya da)?\s*)+)\.?\s*sinif(\s*(?:ve|ya da)\s*(?:uzeri|ustu|ustu|sonrasi))?`)
	classRange = regexp.MustCompile(`(\d)\s*\.?\s*(?:sinif\S*\s+)?(?:ila|ile)\s+(\d)`)
	// "en az 3. sınıf", "3. sınıf öğrencisi ve üzeri", "3. sınıftan itibaren"
	classOpenEnd = regexp.MustCompile(`(?:en az|minimum|min\.?)\s+\d\s*\.?\s*sinif|sinif\S*(?:\s+ogrenci\S*)?\s+(?:(?:ve|veya|ya da)\s+)?(?:uzeri|ustu|sonrasi|itibaren)`)
	digitRe      = regexp.MustCompile(`\d`)
	yearRe       = regexp.MustCompile(`\b(20\d\d)\b`)
	postgradReq  = regexp.MustCompile(`yuksek lisans|master|msc|doktora|phd`)
	// "2027 ve sonrası" and "en geç 2027" name one end of the window only.
	gradOpenEnd   = regexp.MustCompile(`en erken|\bustu\b|no earlier than|not before|sonra(si(nda|ndan)?)?\b|uzeri|itibaren|(or|and) (later|after)\b|onwards?\b|and beyond|\bafter\b|\bfrom 20\d\d$|20\d\d\s*\+`)
	gradNotBefore = regexp.MustCompile(`not before|no earlier than`)
	gradNotAfter  = regexp.MustCompile(`not (?:after|later than)`)
	gradOpenStart = regexp.MustCompile(`not (?:after|later than)|once(si)?\b|en gec|kadar\b|or earlier|\bbefore\b|\bby\b|no later than`)
	finalYearReq  = regexp.MustCompile(`son sinif|final year|final-year`)
)

// ParseClassYears extracts the eligible class years from a requirement such
// as "3-4. sınıf", "3. sınıf ve üzeri", "son sınıf". ok is false when
// nothing could be understood. final means "final-year students".
func ParseClassYears(s string) (years map[int]bool, final, postgrad, ok bool) {
	f := strings.NewReplacer("–", "-", "—", "-").Replace(textnorm.Fold(s))
	f = classRange.ReplaceAllString(f, "$1-$2")
	years = map[int]bool{}
	if strings.Contains(f, "mezun") && !strings.Contains(f, "sinif") {
		return nil, false, false, false
	}
	for _, m := range classNumRe.FindAllStringSubmatch(f, -1) {
		digits := digitRe.FindAllString(m[1], -1)
		var ns []int
		for _, d := range digits {
			n, _ := strconv.Atoi(d)
			if n >= 1 && n <= 7 {
				ns = append(ns, n)
			}
		}
		if len(ns) == 0 {
			continue
		}
		switch {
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
	ok = len(years) > 0 || final || postgrad
	// "3. sınıf veya yeni mezun": graduates are eligible too, so class year
	// cannot exclude a graduate; it still excludes a 1st-year student only
	// if the text lists years explicitly. Keep the plain reading.
	return years, final, postgrad, ok
}

// studentOnly is the pass verdict for student requirements (class year,
// graduation window, GPA) when the profile is not in student mode: they are
// skipped, never a failure, for experienced job seekers.
func studentOnly(p *profile.Profile, now time.Time) bool { return !p.StudentMode(now) }

func checkClassYear(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	if studentOnly(p, now) {
		return pass, ""
	}
	req := j.Requirements.ClassYears
	if req == "" {
		return unknown, i18n.L("match.filter.classUnknown")
	}
	years, final, postgrad, ok := ParseClassYears(req)
	if !ok {
		return unknown, i18n.L("match.filter.classUnparsed", req)
	}
	cy, student := profile.ClassYearAt(p, now)
	if postgrad && len(years) == 0 && !final {
		if profile.HasPostgrad(p) {
			return pass, ""
		}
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
	return fail, i18n.L("match.filter.classFail", req, cy)
}

func checkGraduation(p *profile.Profile, j model.Job, now time.Time) (verdict, string) {
	if studentOnly(p, now) {
		return pass, ""
	}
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
	gy, ok := profile.GraduationYear(p)
	if !ok {
		return unknown, i18n.L("match.filter.noGradYear")
	}
	if gy >= lo && gy <= hi {
		return pass, ""
	}
	return fail, i18n.L("match.filter.gradFail", req, gy)
}

// canonical language keys by folded name.
var langKeys = map[string]string{
	"ingilizce": "en", "english": "en", "turkce": "tr", "turkish": "tr", "almanca": "de", "german": "de",
	"fransizca": "fr", "french": "fr", "ispanyolca": "es", "spanish": "es", "italyanca": "it", "italian": "it",
	"rusca": "ru", "russian": "ru", "arapca": "ar", "arabic": "ar", "japonca": "ja", "japanese": "ja",
	"cince": "zh", "chinese": "zh", "felemenkce": "nl", "dutch": "nl", "portekizce": "pt", "portuguese": "pt",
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

func langKey(f string) string {
	for _, w := range strings.Fields(f) {
		if k, ok := langKeys[w]; ok {
			return k
		}
	}
	return ""
}

func levelRank(f string) int {
	for _, lw := range levelWords {
		for _, w := range lw.words {
			if regexp.MustCompile(`\b` + w + `\b`).MatchString(f) {
				return lw.rank
			}
		}
	}
	return 0
}

var langOr = regexp.MustCompile(`\b(?:veya|ya da|or)\b|/`)

func checkLanguages(p *profile.Profile, j model.Job) (verdict, string) {
	if len(j.Requirements.Languages) == 0 {
		return unknown, i18n.L("match.filter.langUnknown")
	}
	if len(p.Languages) == 0 {
		return unknown, i18n.L("match.filter.noLanguages")
	}
	have := map[string]int{}
	for _, l := range p.Languages {
		if k := langKey(textnorm.Fold(l.Language)); k != "" {
			have[k] = profile.LanguageRank(l.Level)
		}
	}
	decided := false
	for _, req := range j.Requirements.Languages {
		f := textnorm.Fold(req)
		why, met := "", false
		for _, alt := range langOr.Split(f, -1) { // "Almanca veya İngilizce": one is enough
			k := langKey(alt)
			if k == "" {
				continue
			}
			decided = true
			lvl, ok := have[k]
			need := levelRank(alt)
			if need == 0 {
				need = levelRank(f)
			}
			switch {
			case !ok && k != "tr": // the user's own language is rarely listed
				if why == "" {
					why = i18n.L("match.filter.langMissing", req)
				}
			case ok && need > 0 && lvl > 0 && lvl <= need-2:
				why = i18n.L("match.filter.langLow", req)
			default:
				met = true
			}
		}
		if why != "" && !met {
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
	if j.DeadlineAt == "" {
		return unknown, i18n.L("match.filter.noDeadline")
	}
	t := model.ParseTime(j.DeadlineAt)
	if t.IsZero() {
		return unknown, i18n.L("match.filter.deadlineUnparsed")
	}
	if t.Equal(t.Truncate(24 * time.Hour)) {
		t = model.EndOfDay(t) // a date without a time is open for the whole day
	}
	if t.Before(now) {
		return fail, i18n.L("match.filter.deadlinePassed", t.Format("02.01.2006"))
	}
	return pass, ""
}
