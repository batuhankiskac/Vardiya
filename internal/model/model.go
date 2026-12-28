// Package model holds the plain data types shared by the store, the collectors
// and the Wails-bound services. Types here are serialized to the frontend as-is,
// so JSON tags are part of the UI contract (generated TS bindings mirror them).
//
// Timestamps are strings in UTC "2006-01-02T15:04:05Z" form (see TimeFormat).
// That form sorts lexicographically, which the store relies on for range
// comparisons in SQL, and it avoids time.Time zero values leaking to the UI.
//
// Some domain rule tables live here as well (homeCountryTerms, Nationwide,
// RemoteOpenTerms, RemoteTimezoneTerms, the EndOfDay deadline rule): the match
// filters and the store's SQL clauses must apply the very same words, and model
// is the one package both sides import without cycles. Domain packages derive
// from these tables, never redefine them.
package model

import (
	"strings"
	"time"

	"golang.org/x/text/language"
)

// TimeFormat is the only timestamp layout stored or sent to the UI.
const TimeFormat = "2006-01-02T15:04:05Z"

// FormatTime renders t in TimeFormat (UTC). A zero time renders as "".
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(TimeFormat)
}

// ParseTime parses a TimeFormat string; "" or garbage yields the zero time.
func ParseTime(s string) time.Time {
	t, err := time.Parse(TimeFormat, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ATS identifies an applicant tracking system (the "source" of a job).
type ATS string

const (
	ATSGreenhouse      ATS = "greenhouse"
	ATSLever           ATS = "lever"
	ATSAshby           ATS = "ashby"
	ATSWorkable        ATS = "workable"
	ATSSmartRecruiters ATS = "smartrecruiters"
	ATSRecruitee       ATS = "recruitee"
	ATSYouthall        ATS = "youthall"
	ATSManual          ATS = "manual" // added by the user through "URL ile ekle"

	// Aggregators: one source id covers a whole public job feed, the real
	// employer is carried per job (RawJob.Company).
	ATSRemotive       ATS = "remotive"
	ATSRemoteOK       ATS = "remoteok"
	ATSArbeitnow      ATS = "arbeitnow"
	ATSHimalayas      ATS = "himalayas"
	ATSWeWorkRemotely ATS = "weworkremotely"
	ATSHackerNews     ATS = "hackernews"
	// Turkish platform with an auth-free JSON search gateway.
	ATSKariyer ATS = "kariyer"
	// Turkish job platforms read from public HTML pages.
	ATSSecretCV ATS = "secretcv"
	ATSISKUR    ATS = "iskur"
	// Kariyer Kapısı: the public-sector recruitment portal (kamu ilanları),
	// read from the unauthenticated JSON its public listing page uses.
	ATSKariyerKapisi ATS = "kariyerkapisi"
)

// SourceKind groups sources on the Sources screen.
type SourceKind string

const (
	KindATS        SourceKind = "ats"        // one company board
	KindAggregator SourceKind = "aggregator" // multi-employer feed
	KindPlatform   SourceKind = "platform"   // Turkish job platform
)

// DeclPrefix starts the ATS id and slug of every declarative (YAML-defined)
// source; see internal/sources/decl.go.
const DeclPrefix = "x-"

// IsDeclarative reports whether the ATS id belongs to a YAML-defined source.
func (a ATS) IsDeclarative() bool { return strings.HasPrefix(string(a), DeclPrefix) }

// Kind returns the Sources-screen group of an ATS id. Declarative sources are
// partial multi-employer feeds, so they count as aggregators.
func (a ATS) Kind() SourceKind {
	if a.IsDeclarative() {
		return KindAggregator
	}
	switch a {
	case ATSRemotive, ATSRemoteOK, ATSArbeitnow, ATSHimalayas, ATSWeWorkRemotely, ATSHackerNews:
		return KindAggregator
	case ATSKariyer, ATSSecretCV, ATSISKUR, ATSKariyerKapisi, ATSYouthall:
		return KindPlatform
	}
	return KindATS
}

// IsFeed reports whether the source returns a partial or multi-employer
// listing (a search or a recent-items feed). A feed never proves that a job
// is gone, so the collector upserts without closing and only expires jobs
// that were not seen for a long time.
func (a ATS) IsFeed() bool { return a.Kind() != KindATS }

// Remote is the work-place mode of a job.
type Remote string

const (
	RemoteOnsite  Remote = "onsite"
	RemoteHybrid  Remote = "hybrid"
	RemoteRemote  Remote = "remote"
	RemoteUnknown Remote = "unknown"
)

// Job posting languages (Job.Language): the extraction schema's enum. Untyped
// so they compare with the plain string fields directly.
const (
	LanguageTR    = "tr"
	LanguageEN    = "en"
	LanguageOther = "other"
)

// WritingLanguage is the language an application for the job is written and
// prepared in unless the user picks one: Turkish for a Turkish posting,
// English for any other.
func (j Job) WritingLanguage() string {
	if strings.EqualFold(strings.TrimSpace(j.Language), LanguageTR) {
		return LanguageTR
	}
	return LanguageEN
}

// PromptLanguage is the name of a writing language in prompts.
func PromptLanguage(lang string) string {
	if lang == LanguageTR {
		return "Turkish"
	}
	return "English"
}

// EmploymentType is the normalized contract type of a job.
type EmploymentType string

const (
	EmploymentInternship EmploymentType = "internship"
	EmploymentNewGrad    EmploymentType = "new_grad"
	EmploymentFullTime   EmploymentType = "full_time"
	EmploymentPartTime   EmploymentType = "part_time"
	EmploymentContract   EmploymentType = "contract"
	EmploymentUnknown    EmploymentType = "unknown"
)

// UserState is the user's own triage state for a job. Only "new", "saved" and
// "hidden" are set by v0.1 screens; the rest are reserved for the tracker.
type UserState string

const (
	StateNew       UserState = "new"
	StateSaved     UserState = "saved"
	StateHidden    UserState = "hidden"
	StatePreparing UserState = "preparing"
	StateApplied   UserState = "applied"
	StateInterview UserState = "interview"
	StateOffer     UserState = "offer"
	StateRejected  UserState = "rejected"
)

// ValidUserState reports whether s is one of the known states.
func ValidUserState(s UserState) bool {
	switch s {
	case StateNew, StateSaved, StateHidden, StatePreparing, StateApplied, StateInterview, StateOffer, StateRejected:
		return true
	}
	return false
}

// PackTech is the Company.Pack value of the Teknoloji paketi.
const PackTech = "tech"

// PackPublic groups public-sector sources (kamu ilanları). Unlike PackTech it
// is only a UI grouping: such sources serve every profession and stay on
// whatever the profile's role categories are.
const PackPublic = "public"

// Company is one curated employer entry: which ATS board to read and how.
type Company struct {
	Slug    string `json:"slug" yaml:"slug"`       // our stable id, also used in canonical keys
	Name    string `json:"name" yaml:"name"`       // display name
	ATS     ATS    `json:"ats" yaml:"ats"`         // which adapter fetches it
	Board   string `json:"board" yaml:"board"`     // the slug/id on the ATS side
	Region  string `json:"region" yaml:"region"`   // optional ATS region: "eu" selects api.eu.lever.co for Lever
	Country string `json:"country" yaml:"country"` // HQ country hint (ISO-2), informational
	Note    string `json:"note" yaml:"note"`       // why this company is in the list
	NoteEN  string `json:"noteEn" yaml:"note_en"`  // the same for the English UI; not stored in the database
	Website string `json:"website" yaml:"website"` // careers page, informational
	// Countries, when set, keeps only postings located in these ISO-2
	// countries (large global boards where only the Turkey slice matters).
	// SmartRecruiters applies it server-side via ?country=; other adapters
	// are filtered by the collector after normalization.
	Countries []string `json:"countries" yaml:"countries"`
	// Keywords keeps only postings whose title/department/tags match at
	// least one keyword (aggregators and platforms; empty = keep all). The
	// yaml value is only the default for a fresh database: edits made on the
	// Sources screen are stored and never overwritten by SyncCompanies.
	Keywords []string `json:"keywords" yaml:"keywords"`
	// Queries are the sub-requests of a feed source: search phrases (Kariyer.net,
	// Himalayas), categories (Remotive) or feed paths (We Work Remotely).
	Queries []string `json:"queries" yaml:"queries"`
	// Pack groups themed sources: "tech" = the Teknoloji paketi (PackTech,
	// switched by role categories), "public" = kamu sources (PackPublic,
	// grouping only). It is read from companies.yaml (not stored in the database)
	// and exposed by SourceService.ListSources so the UI can group sources.
	Pack string `json:"pack" yaml:"pack"`
	// Custom is "bundled" or "user" for declarative (YAML) sources and "" for
	// every other source. Filled by SourceService.ListSources, not stored.
	Custom string `json:"custom" yaml:"-"`
	// UserAdded marks entries created on the Sources screen ("Şirket ekle");
	// they are not part of companies.yaml and survive SyncCompanies.
	UserAdded bool `json:"userAdded" yaml:"-"`
	// Disabled is the user's per-source switch; disabled sources are skipped
	// by "fetch all" and scheduled runs.
	Disabled bool `json:"disabled" yaml:"-"`
}

// Job is the normalized posting as stored and shown in the detail pane.
type Job struct {
	ID           int64  `json:"id"`
	CanonicalKey string `json:"canonicalKey"`
	Source       ATS    `json:"source"`
	SourceID     string `json:"sourceId"`
	URL          string `json:"url"`
	ApplyURL     string `json:"applyUrl"`
	Title        string `json:"title"`
	Company      string `json:"company"`
	CompanySlug  string `json:"companySlug"`
	// EmployerSlug keys the watchlist, card and notes of the employer: its name,
	// wherever the job was found. Set by GetJob.
	EmployerSlug    string         `json:"employerSlug"`
	Department      string         `json:"department"`
	LocationText    string         `json:"locationText"`
	City            string         `json:"city"`
	Country         string         `json:"country"` // ISO-2 upper case, "" if unknown
	Remote          Remote         `json:"remote"`
	EmploymentType  EmploymentType `json:"employmentType"`
	Seniority       string         `json:"seniority"`
	DescriptionHTML string         `json:"descriptionHtml"` // sanitized, safe to render
	DescriptionText string         `json:"descriptionText"`
	PostedAt        string         `json:"postedAt"`
	DeadlineAt      string         `json:"deadlineAt"`
	UserDeadline    string         `json:"userDeadline"` // the tracker's own date, which wins; only JobService.GetJob fills it
	SalaryText      string         `json:"salaryText"`
	// Structured salary parsed from SalaryText (internal/salary); nil/"" when
	// the text states no readable amount. SalaryNet nil = net/gross unknown.
	SalaryMin      *float64  `json:"salaryMin"`
	SalaryMax      *float64  `json:"salaryMax"`
	SalaryCurrency string    `json:"salaryCurrency"` // TRY | EUR | USD | GBP
	SalaryPeriod   string    `json:"salaryPeriod"`   // month | year | hour | day | week
	SalaryNet      *bool     `json:"salaryNet"`
	Language       string    `json:"language"` // LanguageTR | LanguageEN | LanguageOther
	FirstSeenAt    string    `json:"firstSeenAt"`
	LastSeenAt     string    `json:"lastSeenAt"`
	Closed         bool      `json:"closed"`
	UserState      UserState `json:"userState"`
	Notes          string    `json:"notes"`

	// Extraction results (see internal/pipeline). Zero values mean "unknown".
	RoleCategory     string       `json:"roleCategory"`
	Summary          string       `json:"summary"` // one-line Turkish summary
	SkillsRequired   []string     `json:"skillsRequired"`
	SkillsNice       []string     `json:"skillsNice"`
	Requirements     Requirements `json:"requirements"`
	Evidence         []Evidence   `json:"evidence"`
	ExtractedAt      string       `json:"extractedAt"`
	ExtractionStatus string       `json:"extractionStatus"` // "" | queued | done | failed
	ExtractionError  string       `json:"extractionError"`
	// FieldSrc records who decided a field: "jsonld", "llm" or "user".
	// Fields not listed come from the board / title heuristics.
	FieldSrc map[string]string `json:"fieldSrc"`

	// Matching (see internal/match). MatchStatus "" means never matched.
	MatchStatus string  `json:"matchStatus"` // "" | filtered_out | prefiltered | ranked
	MatchScore  float64 `json:"matchScore"`  // 0-100, meaningful when ranked
	MatchPre    float64 `json:"matchPre"`    // local prefilter score 0-1
	MatchStale  bool    `json:"matchStale"`  // profile or posting changed since this result
	// MatchRewritten: it is stale because the employer rewrote the posting.
	MatchRewritten bool          `json:"matchRewritten"`
	MatchedAt      string        `json:"matchedAt"`
	MatchReasons   *MatchReasons `json:"matchReasons"`

	// Postings lists every board posting merged into this job (dedup keeps
	// all of them). The collector fills it with at least the primary posting.
	Postings []Posting `json:"postings"`

	// Flags are quality findings (stale, duplicate, suspicious, no apply
	// link) computed by internal/quality; empty when none apply.
	Flags []JobFlag `json:"flags"`
}

// JobFlag is one quality finding about a job (see internal/quality).
type JobFlag struct {
	Code   string `json:"code"`   // stale | duplicate | suspicious | no_apply_link
	Detail string `json:"detail"` // Turkish explanation shown in the UI
	Ref    int64  `json:"ref"`    // duplicate group id for "duplicate", else 0
}

// Requirements are eligibility conditions extracted from the posting text.
type Requirements struct {
	ClassYears       string   `json:"classYears"`       // e.g. "3. sınıf", "3-4. sınıf"
	GPAMin           float64  `json:"gpaMin"`           // 0 = not stated
	GraduationWindow string   `json:"graduationWindow"` // e.g. "2026 mezunu"
	Languages        []string `json:"languages"`        // e.g. "İngilizce (iyi)"
	Other            []string `json:"other"`            // short free-form conditions
}

// Evidence is a verbatim quote from the posting backing a non-obvious field.
type Evidence struct {
	Field string `json:"field"`
	Quote string `json:"quote"`
}

// Extraction status values stored in jobs.extraction_status.
const (
	ExtractionNone   = ""
	ExtractionQueued = "queued"
	ExtractionDone   = "done"
	ExtractionFailed = "failed"
)

// Posting is one board entry (source + id + URL) that maps to a job.
type Posting struct {
	Source   ATS    `json:"source"`
	SourceID string `json:"sourceId"`
	URL      string `json:"url"`
	ApplyURL string `json:"applyUrl"`
	Active   bool   `json:"active"`
}

// JobSummary is the light row used by the virtualized inbox list.
type JobSummary struct {
	ID             int64          `json:"id"`
	Title          string         `json:"title"`
	Company        string         `json:"company"`
	CompanySlug    string         `json:"companySlug"`
	Source         ATS            `json:"source"`
	LocationText   string         `json:"locationText"`
	City           string         `json:"city"`
	Country        string         `json:"country"`
	Remote         Remote         `json:"remote"`
	EmploymentType EmploymentType `json:"employmentType"`
	PostedAt       string         `json:"postedAt"`
	FirstSeenAt    string         `json:"firstSeenAt"`
	Closed         bool           `json:"closed"`
	UserState      UserState      `json:"userState"`
	RoleCategory   string         `json:"roleCategory"`
	// ExtractionStatus mirrors Job.ExtractionStatus for the list badge.
	ExtractionStatus string  `json:"extractionStatus"`
	DeadlineAt       string  `json:"deadlineAt"`
	MatchStatus      string  `json:"matchStatus"`
	MatchScore       float64 `json:"matchScore"`
	MatchPre         float64 `json:"matchPre"`
	MatchLocal       int     `json:"matchLocal"` // approximate fit (0-100) while there is no score
	MatchStale       bool    `json:"matchStale"`
	// Flags lists the quality flag codes of the job (see JobFlag).
	Flags []string `json:"flags"`
}

// Place is where the job is: the city the user corrected, else what the posting says.
func (j Job) Place() string {
	if j.LocationText == "" || j.City != "" && j.FieldSrc["city"] == "user" {
		return j.City
	}
	return j.LocationText
}

// JobFilter is the inbox filter. Empty slices mean "no constraint".
type JobFilter struct {
	Types     []EmploymentType `json:"types"`
	Remote    []Remote         `json:"remote"`
	Cities    []string         `json:"cities"`
	Countries []string         `json:"countries"`
	Companies []string         `json:"companies"` // company slugs
	Sources   []ATS            `json:"sources"`
	States    []UserState      `json:"states"` // empty = everything except hidden
	// RoleCategories restricts to these role categories (empty = all).
	RoleCategories []string `json:"roleCategories"`
	Query          string   `json:"query"`
	// HideClosed drops jobs that disappeared from their board.
	HideClosed bool `json:"hideClosed"`
	// Sort: "newest" (posted, falling back to first seen; default), "first_seen"
	// or "match" (ranked by LLM score, then prefiltered by local score).
	Sort string `json:"sort"`
	// MinScore > 0 keeps only jobs scoring at least this much; a job no provider
	// scored counts with its approximate fit.
	MinScore int `json:"minScore"`
	// HideFilteredOut drops jobs the hard filters excluded.
	HideFilteredOut bool `json:"hideFilteredOut"`
	// HideSuspicious drops jobs flagged "suspicious" by internal/quality.
	HideSuspicious bool `json:"hideSuspicious"`
	// HideStale drops jobs flagged "stale" by internal/quality.
	HideStale bool `json:"hideStale"`
	// Levels is an OR-group of quick "kıdem" chips: "internship" and "new_grad"
	// match the employment type, "junior" matches seniority junior or intern,
	// and intern|mid|senior|lead|manager|director match that seniority.
	// Empty = no restriction. ANDed with Types and the other facets.
	Levels []string `json:"levels"`
	// Places is an OR-group of locations: a city name (matched on city or
	// location text, Turkish-fold tolerant), the token "remote" (remote
	// postings open to HomeCountry, default Turkey) or "unknown" (postings that
	// name no city). Empty = no restriction.
	Places []string `json:"places"`
	// HideSenior drops postings whose extracted seniority is senior or above.
	// Kept for old saved views; new UIs send Seniority instead.
	HideSenior bool `json:"hideSenior"`
	// Seniority keeps postings whose seniority is one of these levels
	// (intern|junior|mid|senior|lead|manager|director, OR-group) or is unknown
	// ("unknown never excludes"). The UI fills it from the profile's wanted
	// seniority. Empty = no restriction.
	Seniority []string `json:"seniority"`
	// HomeCountry is the user's ISO-2 country (profile Basics.Country) for the
	// "remote" place token: remote postings open to this country. "" = "TR".
	HomeCountry string `json:"homeCountry"`
}

// DefaultHomeCountry is the home country when the profile names none.
const DefaultHomeCountry = "TR"

// CountryCode upper-cases an ISO-2 code; "UK", which is no ISO code but often
// written, is GB.
func CountryCode(cc string) string {
	if cc = strings.ToUpper(cc); cc == "UK" {
		return "GB"
	}
	return cc
}

// IsCountry reports an ISO-2 code (or "UK").
func IsCountry(cc string) bool {
	if len(cc) != 2 {
		return false
	}
	r, err := language.ParseRegion(CountryCode(cc))
	return err == nil && r.IsCountry()
}

// HomeCountryOr returns the code of cc, or DefaultHomeCountry when empty or no code
// of a country.
func HomeCountryOr(cc string) string {
	if IsCountry(cc) {
		return CountryCode(cc)
	}
	return DefaultHomeCountry
}

// homeCountryTerms are folded (textnorm.Fold) location words naming a home
// country or its biggest city: a remote posting whose location text names
// them is open to someone living there. Unknown codes fall back to the code.
var homeCountryTerms = map[string][]string{
	"TR": {"turkey", "turkiye", "istanbul"},
	"DE": {"germany", "deutschland", "berlin", "dach"},
	"GB": {"united kingdom", "england", "london", "great britain", "uk"},
	"NL": {"netherlands", "holland", "amsterdam"},
	"FR": {"france", "paris"},
	"US": {"united states", "usa", "us"},
	"AZ": {"azerbaijan", "azerbaycan", "baku"},
	"CY": {"cyprus", "kibris"},
	"IT": {"italy", "italia"}, "ES": {"spain", "espana"}, "PL": {"poland", "polska"}, "PT": {"portugal"}, "BE": {"belgium"},
	"AT": {"austria", "osterreich", "dach"}, "CH": {"switzerland", "schweiz", "dach"}, "SE": {"sweden"}, "DK": {"denmark"}, "NO": {"norway"},
	"FI": {"finland"}, "IE": {"ireland"}, "GR": {"greece"}, "RO": {"romania"}, "BG": {"bulgaria"}, "HU": {"hungary"},
	"CZ": {"czech republic", "czechia"}, "UA": {"ukraine"}, "RS": {"serbia"}, "CA": {"canada"}, "AU": {"australia"}, "IN": {"india"},
}

// europeanHome marks home countries covered by "Europe"/"EMEA" remote postings.
var europeanHome = map[string]bool{"TR": true, "DE": true, "GB": true, "NL": true, "FR": true, "CY": true, "AZ": true,
	"IT": true, "ES": true, "PL": true, "PT": true, "BE": true, "AT": true, "CH": true, "SE": true, "DK": true, "NO": true,
	"FI": true, "IE": true, "GR": true, "RO": true, "BG": true, "HU": true, "CZ": true, "UA": true, "RS": true}

// Nationwide holds folded "cities" that stand for the whole home country.
var Nationwide = []string{"turkiye", "turkey", "turkiye geneli", "tum turkiye", "yurt geneli", "tum iller",
	"81 il", "tum sehirler", "cesitli sehirler", "birden fazla sehir", "nationwide",
	"multiple locations", "various locations", "deutschlandweit", "bundesweit"}

// RemoteOpenTerms returns the folded location words that make a remote
// posting count as open to someone in country cc: worldwide wording, the
// home country's names and, for European homes, Europe/EMEA.
func RemoteOpenTerms(cc string) []string {
	cc = HomeCountryOr(cc)
	out := []string{"worldwide", "anywhere", "global", "international"}
	if europeanHome[cc] {
		out = append(out, "emea", "europe", "avrupa")
	}
	if t, ok := homeCountryTerms[cc]; ok {
		out = append(out, t...)
	} else {
		out = append(out, strings.ToLower(cc))
	}
	return out
}

// remoteTimezoneTerms are the folded words that phrase a remote posting by
// time zone rather than by a country ("UTC+0 to +3", "GMT+2"): such a posting
// is open beyond one country, so it never counts as restricted to a single
// foreign one. match.remoteRestrictedAbroad builds its matcher and the
// store's "remote" place filter builds its SQL clause from this one list, so
// the two sides of the rule cannot drift apart.
var remoteTimezoneTerms = []string{"utc", "gmt", "cet", "timezone"}

// RemoteTimezoneTerms returns the folded time-zone words that make a remote
// posting count as open beyond one country (see remoteTimezoneTerms).
func RemoteTimezoneTerms() []string {
	return append([]string(nil), remoteTimezoneTerms...)
}

// Page is offset pagination. Limit is clamped by the store.
type Page struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}

// FacetCount is one value of a facet with the number of jobs matching the
// current filter when this facet's own constraint is ignored.
type FacetCount struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Facets groups facet counts for the filter column.
type Facets struct {
	Types     []FacetCount `json:"types"`
	Remote    []FacetCount `json:"remote"`
	Cities    []FacetCount `json:"cities"`
	Countries []FacetCount `json:"countries"`
	Companies []FacetCount `json:"companies"`
	Sources   []FacetCount `json:"sources"`
	States    []FacetCount `json:"states"`
	Roles     []FacetCount `json:"roles"`
}

// JobList is one page of results plus totals and facets.
type JobList struct {
	Items  []JobSummary `json:"items"`
	Total  int          `json:"total"`
	Facets Facets       `json:"facets"`
}

// SourceStatus is one row of the Sources screen.
type SourceStatus struct {
	Company       Company    `json:"company"`
	Kind          SourceKind `json:"kind"`
	JobCount      int        `json:"jobCount"`      // open jobs
	ClosedCount   int        `json:"closedCount"`   // jobs seen before, now gone
	OwnCount      int        `json:"ownCount"`      // open jobs; one that two sources share counts for the first only
	LastFetchAt   string     `json:"lastFetchAt"`   // last attempt
	LastSuccessAt string     `json:"lastSuccessAt"` // last successful fetch
	LastError     string     `json:"lastError"`     // empty when the last attempt succeeded
	LastDuration  int64      `json:"lastDurationMs"`
}

// FetchProgress is emitted on the "collect:progress" event while a fetch runs.
type FetchProgress struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`     // companies in this run
	Done       int    `json:"done"`      // companies finished (ok or error)
	Failed     int    `json:"failed"`    // companies that errored
	Current    string `json:"current"`   // slug of the company that just finished
	JobsSeen   int    `json:"jobsSeen"`  // postings returned by boards so far
	NewJobs    int    `json:"newJobs"`   // jobs inserted for the first time
	LastError  string `json:"lastError"` // most recent error message, if any
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
}

// ProviderConfig is one configured LLM provider. The API key is never part
// of it: keys live in the OS keychain, keyed by ID.
type ProviderConfig struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`   // openai | anthropic | cli_* (see llm.Kind)
	Preset         string `json:"preset"` // preset id used to prefill the form ("" = custom)
	BaseURL        string `json:"baseUrl"`
	Model          string `json:"model"` // default model of the provider
	CLIPath        string `json:"cliPath"`
	MaxConcurrency int    `json:"maxConcurrency"` // 0 = kind default
}

// UsageRecord is one row of llm_usage.
type UsageRecord struct {
	TS         string
	ProviderID string
	Model      string
	Task       string
	TokensIn   int
	TokensOut  int
	CostUSD    float64
	CostKnown  bool
	DurationMs int64
	OK         bool
	CacheHit   bool
	Error      string
}

// UsageSummary aggregates usage of one provider+model for the settings screen.
type UsageSummary struct {
	ProviderID string  `json:"providerId"`
	Model      string  `json:"model"`
	Calls      int     `json:"calls"`
	CacheHits  int     `json:"cacheHits"`
	Errors     int     `json:"errors"`
	TokensIn   int     `json:"tokensIn"`
	TokensOut  int     `json:"tokensOut"`
	CostUSD    float64 `json:"costUsd"`
	CostKnown  bool    `json:"costKnown"` // false for subscription CLIs / unknown prices
}

// PipelineProgress is emitted on "pipeline:progress" while the job queue works.
type PipelineProgress struct {
	Active    bool   `json:"active"`  // anything pending or running
	Pending   int    `json:"pending"` // waiting (incl. scheduled retries)
	Running   int    `json:"running"`
	Done      int    `json:"done"`   // finished since this batch started
	Failed    int    `json:"failed"` // gave up since this batch started
	Total     int    `json:"total"`  // pending + running + done + failed
	LastError string `json:"lastError"`
	Current   string `json:"current"` // title of the job being processed
	// Retrying counts items that failed and wait for another try; LastError is theirs then.
	Retrying int `json:"retrying"`
	// Stoppable counts pending and running items Cancel removes (not the autopilot's).
	Stoppable int `json:"stoppable"`
	// Stopped: the user cut the last batch short.
	Stopped bool `json:"stopped"`
}

// Match status values stored in jobs.match_status.
const (
	MatchNone        = ""
	MatchFilteredOut = "filtered_out"
	MatchPrefiltered = "prefiltered"
	MatchRanked      = "ranked"
)

// FilterOutcome is one hard-filter finding: which filter and why.
type FilterOutcome struct {
	Filter string `json:"filter"` // employment_type | location | role_category | class_year | graduation | language | gpa | deadline | seniority
	Detail string `json:"detail"` // short Turkish explanation
}

// HardFilterResult is the code-side eligibility check. Failed lists the
// filters that excluded the job; Unknown lists filters that could not be
// decided because the posting does not say (unknown never excludes).
type HardFilterResult struct {
	Passed  bool            `json:"passed"`
	Failed  []FilterOutcome `json:"failed"`
	Unknown []FilterOutcome `json:"unknown"`
}

// RubricRow is the LLM's judgement of one posting requirement.
type RubricRow struct {
	Text         string   `json:"text"`
	Weight       string   `json:"weight"`       // must | should | nice
	WeightSource string   `json:"weightSource"` // stated | structure | estimated
	Status       string   `json:"status"`       // met | partial | not_met | unknown
	FactIDs      []string `json:"factIds"`      // profile fact IDs backing the judgement
	Note         string   `json:"note"`
}

// MatchReasons is stored as JSON in jobs.match_reasons.
type MatchReasons struct {
	Filter    HardFilterResult `json:"filter"`
	Method    string           `json:"method"`    // embedding | bm25
	Prefilter float64          `json:"prefilter"` // 0-1
	// Local is the approximate fit (0-100) of a job no provider scored, and
	// LocalSkills the profile skills its posting mentions (match.LocalFit).
	Local         int         `json:"local"`
	LocalSkills   []string    `json:"localSkills"`
	Rubric        []RubricRow `json:"rubric"`
	Verdict       string      `json:"verdict"` // one Turkish line
	Gaps          []string    `json:"gaps"`
	Capped        bool        `json:"capped"` // a missing must-have capped the score
	Forced        bool        `json:"forced"` // user asked although a hard filter failed
	Provider      string      `json:"provider"`
	Model         string      `json:"model"`
	PromptVersion string      `json:"promptVersion"`
}

// MatchProgress is emitted on "match:progress" while a matching run works.
type MatchProgress struct {
	Active    bool   `json:"active"`
	Phase     string `json:"phase"` // filter | prefilter | rerank | done
	Total     int    `json:"total"` // jobs in the run
	Done      int    `json:"done"`
	Reranked  int    `json:"reranked"` // LLM calls finished
	ToRerank  int    `json:"toRerank"` // LLM calls planned
	Failed    int    `json:"failed"`
	Current   string `json:"current"`
	LastError string `json:"lastError"`
	Summary   string `json:"summary"` // set when the run finished
}

// ApplicationRow is the stored form of an application package: the generated
// parts are JSON strings owned by internal/apply (store stays free of it).
type ApplicationRow struct {
	ID             int64  `json:"id"`
	JobID          int64  `json:"jobId"`
	Status         string `json:"status"`
	Lang           string `json:"lang"`
	Selection      string `json:"selection"`
	Bullets        string `json:"bullets"`
	Letter         string `json:"letter"`
	Answers        string `json:"answers"`
	Template       string `json:"template"` // classic | modern
	ProfileVersion string `json:"profileVersion"`
	ProfileVariant string `json:"profileVariant"` // active profile variant slug at generation (""/main = default)
	PDFPath        string `json:"pdfPath"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	PostingChanged int    `json:"postingChanged"` // parts written before the employer rewrote the posting: 1 CV, 2 letter, 4 answers
}

// ApplicationSummary is one row of the "Başvurular" list.
type ApplicationSummary struct {
	ID             int64  `json:"id"`
	JobID          int64  `json:"jobId"`
	Status         string `json:"status"`
	Lang           string `json:"lang"`
	UpdatedAt      string `json:"updatedAt"`
	PDFPath        string `json:"pdfPath"`
	ProfileVersion string `json:"profileVersion"`
	ProfileVariant string `json:"profileVariant"`
	Title          string `json:"title"`
	Company        string `json:"company"`
	URL            string `json:"url"`
	ApplyURL       string `json:"applyUrl"`
	DeadlineAt     string `json:"deadlineAt"`
	UserState      string `json:"userState"`
}

// IsDateOnly reports whether t is a deadline that names only a date, in the
// raw form boards and JSON-LD produce for one: midnight UTC of the named day.
// collect.Normalize, match.checkDeadline and programs.DetectOpen all
// recognize it here and read it as the whole day (EndOfDay); a real
// timestamp passes through untouched.
func IsDateOnly(t time.Time) bool {
	return !t.IsZero() && t.Equal(t.Truncate(24*time.Hour))
}

// EndOfDay is the stored form of a deadline that names only a date: 23:59:59
// Turkish time (UTC+3) of t's calendar day. The hand editor writes the same
// value; 23:59:59 UTC would already be the next day in Turkey.
func EndOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 20, 59, 59, 0, time.UTC)
}

// IsEndOfDay reports whether t is a date-only deadline made by EndOfDay.
func IsEndOfDay(t time.Time) bool { return !t.IsZero() && t.Equal(EndOfDay(t.UTC())) }

// DeadlineIn returns the deadline t on the clock of loc. One that names only a
// date is the end of that day in every time zone, not of the day in Turkey.
func DeadlineIn(t time.Time, loc *time.Location) time.Time {
	if !IsEndOfDay(t) {
		return t.In(loc)
	}
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 23, 59, 59, 0, loc)
}

// DeadlineEnd is the moment a deadline has passed in loc. The date pickers start
// at 00:00, so midnight on the user's clock is a date without a time too.
func DeadlineEnd(t time.Time, loc *time.Location) time.Time {
	at := DeadlineIn(t, loc)
	if y, m, d := at.Date(); at.Equal(time.Date(y, m, d, 0, 0, 0, 0, loc)) {
		return time.Date(y, m, d, 23, 59, 59, 0, loc)
	}
	return at
}

// PromptPlaces is the location text for a prompt. An opening merged from
// hundreds of towns would cost more than the posting itself, and every town
// added or closed would score it again.
func PromptPlaces(loc string) string {
	const most = 1000 // all 81 provinces fit
	r := []rune(loc)
	if len(r) <= most {
		return loc
	}
	cut := string(r[:most])
	if i := strings.LastIndex(cut, " / "); i > 0 {
		cut = cut[:i]
	}
	return cut + " / … (and more places)"
}
