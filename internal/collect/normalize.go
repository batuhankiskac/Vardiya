package collect

import (
	"html"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Normalize turns a board posting into a stored Job: it sanitizes the
// description and derives employment type, remote mode, city, country,
// seniority and language. All keyword matching runs on textnorm.Fold output,
// so patterns below are ASCII lower case ("staj", "muhendis", "istanbul").
func Normalize(c model.Company, r sources.RawJob) model.Job {
	descHTML := SanitizeHTML(r.DescriptionHTML)
	descText := htmlToText(descHTML)
	title := plainField(r.Title)
	loc := plainField(r.LocationText)

	j := model.Job{
		Source:          c.ATS,
		SourceID:        r.SourceID,
		URL:             r.URL,
		ApplyURL:        r.ApplyURL,
		Title:           title,
		Company:         c.Name,
		CompanySlug:     c.Slug,
		Department:      plainField(r.Department),
		LocationText:    loc,
		DescriptionHTML: descHTML,
		DescriptionText: descText,
		PostedAt:        r.PostedAt,
		DeadlineAt:      endOfDay(r.DeadlineAt),
		SalaryText:      textnorm.Collapse(r.SalaryText),
	}
	j.EmploymentType = ClassifyEmployment(title, r.EmploymentHint)
	j.Seniority = ClassifySeniority(title, j.EmploymentType)
	j.Remote = contract.ClassifyRemote(title, loc, r.RemoteHint)
	j.City, j.Country = contract.ResolvePlace(loc, r.CityHint, r.CountryHint)
	j.Language = contract.DetectLanguage(title + " " + descText)
	j.RoleCategory = roles.FromTitle(title, j.Department)
	j.FieldSrc = structuredSources(j, r)
	if emp := plainField(r.Company); emp != "" {
		// Aggregator posting: the feed is the source, the employer is the
		// company. Keying on the employer name lets the same job seen on two
		// feeds (or a feed and the company's own ATS) merge into one.
		j.Company = emp
		j.CanonicalKey = CanonicalKey(emp, title, j.City)
		if c.ATS == model.ATSISKUR || c.ATS == model.ATSKariyerKapisi {
			// İŞKUR hides the employer: equal titles are different jobs. A
			// public body names all its calls alike ("Sözleşmeli personel alım
			// ilanı"); each has its own positions and deadline.
			j.CanonicalKey += "|" + r.SourceID
		}
	} else {
		j.CanonicalKey = CanonicalKey(c.Slug, title, j.City)
	}
	if c.ATS.IsFeed() && c.ATS != model.ATSYouthall && r.SourceID != "" && textnorm.Key(j.Company) == textnorm.Key(c.Name) && !strings.HasSuffix(j.CanonicalKey, "|"+r.SourceID) {
		j.CanonicalKey += "|" + r.SourceID // the source does not name the employer either
	}
	j.Postings = []model.Posting{{Source: c.ATS, SourceID: r.SourceID, URL: r.URL, ApplyURL: r.ApplyURL, Active: true}}
	// The structured salary is parsed here, at ingestion, so the store only
	// writes columns (FAZ 6C: no domain rules inside the store).
	salary.ApplyToJob(&j)
	return j
}

// plainField cleans a one-line field.
func plainField(s string) string { return textnorm.Plain(s) }

// endOfDay moves a deadline that is a bare date (00:00 UTC) to the last second
// of that day, the form extraction and the user interface store too. What
// counts as date-only is model.IsDateOnly, the same rule match.checkDeadline
// and programs.DetectOpen apply; anything else keeps its original string.
func endOfDay(ts string) string {
	t := model.ParseTime(ts)
	if !model.IsDateOnly(t) {
		return ts
	}
	return model.FormatTime(model.EndOfDay(t))
}

// structuredSources marks fields that carry a value taken from JSON-LD.
func structuredSources(j model.Job, r sources.RawJob) map[string]string {
	src := map[string]string{}
	for _, f := range r.Structured {
		switch f {
		case "posted_at":
			if j.PostedAt != "" {
				src[f] = "jsonld"
			}
		case "employment_type":
			if j.EmploymentType != model.EmploymentUnknown && j.EmploymentType == r.EmploymentHint {
				src[f] = "jsonld"
			}
		case "city":
			if j.City != "" {
				src[f] = "jsonld"
			}
		case "country":
			if j.Country != "" {
				src[f] = "jsonld"
			}
		case "deadline":
			if j.DeadlineAt != "" {
				src[f] = "jsonld"
			}
		case "remote":
			if j.Remote != model.RemoteUnknown {
				src[f] = "jsonld"
			}
		}
	}
	return src
}

// CanonicalKey is normalized(company) | normalized(title) | normalized(city).
// Two postings with the same key are the same job (dedup merges them).
// "+" and "#" at the end of a word stay in the title, so "C++ Developer",
// "C# Developer" and "C Developer" are three jobs. Rows stored before that rule
// are found by store.upsertJob through the key without these signs.
func CanonicalKey(companySlug, title, city string) string {
	return textnorm.Key(companySlug) + "|" + textnorm.SignedKey(title) + "|" + textnorm.Key(city)
}

// Title keyword patterns, matched against textnorm.Fold(title). Word
// boundaries matter: "Internal Tools" must not be an internship, so "intern"
// only matches as a whole word (plus its plural / -ship forms).
var (
	// Turkish words are matched as stems (staj\w*) because suffixes attach to
	// them: "Stajyeri", "Stajı", "Stajyerleri".
	reInternship = regexp.MustCompile(`\b(intern|interns|internship|internships|staj\w*|praktikum|werkstudent|working student|co-op|apprentice|apprenticeship|summer analyst)\b`)
	// reNewGrad is only for explicit graduate / early-career programmes.
	// "Junior", "Jr", "Associate" or "entry level" are seniority words
	// (ClassifySeniority → "junior"), not an employment type: a junior
	// accountant job is a regular full-time job open to anyone.
	reNewGrad  = regexp.MustCompile(`\b(new grad|new graduate|new graduates|recent graduate|graduate program|graduate programme|graduate scheme|graduate engineer|graduate software|yeni mezun\w*|early career|early careers|early-career|management trainee|trainee|trainee program|mt program|yetenek programi|kariyer programi|genc yetenek)\b`)
	rePartTime = regexp.MustCompile(`\b(part time|part-time|yari zamanli|yarim zamanli|kismi zamanli|kismi sureli)\b`)
	reContract = regexp.MustCompile(`\b(contract|contractor|freelance|freelancer|temporary|sozlesmeli|proje bazli|fixed term|fixed-term)\b`)
	// reContractSure: "contract" alone may be the field of work ("Contract Manager").
	reContractSure = regexp.MustCompile(`\b(freelance|freelancer|temporary|sozlesmeli|proje bazli|fixed term|fixed-term|contract (position|role|basis)|contract to hire)\b|(^|[-–—,(|[/:] ?)((\d+[ -]?(day|week|month|year)s?|(short|long)[ -]term)[ -])?contract(or)? ?([-–—,:)|\]]|$)|\b\d+[ -]?(week|month|year)s?[ -]contract\b`)
)

// reNoInternship: a lawyer who has finished the training, and whoever runs a
// programme for interns or beginners.
var reNoInternship = regexp.MustCompile(`\bstaj(i|ini)? ?(tamamlamis|tamamlayan|tamamlanmis|bitirmis|bitiren|bitmis|yapmis)\b|\b(staj|intern|interns|internships?|apprenticeships?|early[ -]careers?|graduate)( program\w*)? (koordinator|sorumlu|uzman|coordinator|manager|specialist|recruiter)\w*`)

// reCoOpShop: the British shops and bank of that name, not a term of work during
// one's studies ("Accounting, Co-op").
var reCoOpShop = regexp.MustCompile(`\bco-op (bank|food\w*|funeral\w*|insurance|stores?|shops?|supermarket|retail|group|team)\b|\b(team member|team leader|(store|shop|sales) (manager|assistant|colleague|supervisor)|customer (assistant|service assistant)|cashier|(delivery|van|hgv|lorry) driver|supervisor|stocker|baker|butcher|guard|(warehouse )?operative|pharmacist|florist)\b.*\bco-op`)

// reCoOpTerm: these are terms of work of students, whatever the job is called.
var reCoOpTerm = regexp.MustCompile(`\b(fall|spring|summer|winter|20\d\d|student)\b`)

var reFullTime = regexp.MustCompile(`\b(full[ -]?time|tam zamanli|tam sureli|tam ?(/|-|ve|veya|ya da) ?(yari|yarim|kismi)|full ?(/|-|or|and|&) ?part[ -]?time|(yari|yarim|kismi) ?(/|-|ve|veya|ya da) ?tam)\b`)

// ClassifyEmployment decides the employment type. Title keywords win for the
// early-career types (an "Intern" posting is often labelled "Full-time" by
// the board because it is a full-time internship); otherwise the board hint
// is used, unless the title says part-time or contract.
func ClassifyEmployment(title string, hint model.EmploymentType) model.EmploymentType {
	t := reNoInternship.ReplaceAllString(textnorm.Fold(title), " ")
	labelled := hint != "" && hint != model.EmploymentUnknown && hint != model.EmploymentInternship
	if labelled && reCoOpShop.MatchString(t) && !reCoOpTerm.MatchString(t) {
		t = strings.ReplaceAll(t, "co-op", " ") // the shops of the Co-op
	}
	either := reFullTime.MatchString(t) && (rePartTime.MatchString(t) || strings.Contains(t, "part")) // the applicant chooses
	if either && hint == model.EmploymentPartTime {
		hint = model.EmploymentUnknown
	}
	switch {
	case reInternship.MatchString(t):
		return model.EmploymentInternship
	case reNewGrad.MatchString(t):
		return model.EmploymentNewGrad
	case hint == model.EmploymentInternship:
		return model.EmploymentInternship
	case !either && rePartTime.MatchString(t):
		return model.EmploymentPartTime
	case reContractSure.MatchString(t):
		return model.EmploymentContract
	case hint != "" && hint != model.EmploymentUnknown:
		return hint
	case reContract.MatchString(t):
		return model.EmploymentContract
	}
	return model.EmploymentUnknown
}

// technicalWork: the occupations with the level "staff".
const technicalWork = `(engineer|developer|scientist|architect|designer|researcher|programmer)`

var reSeniority = []struct {
	re    *regexp.Regexp
	value string
}{
	// Assistants, secretaries and drivers carry the boss's title: no guess. A
	// "Yönetici Adayı" is a beginner; "Junior / Senior" is either.
	{regexp.MustCompile(`\b(mudur|direktor|yonetici|baskan|ceo|cfo|cto|coo)\w*('\w+)? (asistan|sekreter|sofor)\w*|\b(director|manager|principal|ceo|cfo|cto|coo)('?s)? (assistant|secretary|driver)\b|\b(assistant|secretary|driver) to (the )?|^(junior|jr)\b\.? ?(/|-|to|or|and|&) ?(senior|sr)\b`), ""},
	// The level in front is that of the job: "Junior Product Manager".
	{regexp.MustCompile(`^(junior|jr|entry[ -]level)\b|^associate (product|project|account|program|programme|marketing|brand|category) manager\b|\((junior|jr)\)|[-–,] ?(junior|jr)$`), "junior"},
	{regexp.MustCompile(`\b(yonetici asistan\w*|executive assistant|genel mudur asistan\w*|personal assistant|(yonetici|mudur|sef)\w* aday\w*)\b`), ""},
	// Values are the closed set intern|junior|mid|senior|lead|manager|director
	// (contract.SeniorityLevels). Staff/principal
	// individual contributors count as senior; outside the technical ladder
	// "staff" is no level ("Staff Nurse", "Kitchen Staff", "Staff Accountant"); in it
	// the word stands anywhere ("Staff+ Engineer", "Software Engineer, Staff").
	{regexp.MustCompile(`\b(director|direktor\w*|head of|vp|vice president|chief|genel mudur\w*|cxo|ceo|cfo|cto|coo)\b`), "director"},
	{regexp.MustCompile(`\b(manager|mudur\w*|yonetici|yoneticisi|sef|sefi|supervisor|amir\w*)\b`), "manager"},
	{regexp.MustCompile(`\b(lead|tech lead|team lead|takim lideri|ekip lideri|ustabasi)\b`), "lead"},
	{regexp.MustCompile(`\b(principal|distinguished|fellow|staff\b.*\b` + technicalWork + `|` + technicalWork + `\b.*\bstaff|senior|sr|kidemli|iii|iv)\b`), "senior"},
	{regexp.MustCompile(`\b(mid|mid-level|intermediate|ii)\b`), "mid"},
	{regexp.MustCompile(`\b(junior|jr|entry level|entry-level|associate|uzman yardimcisi|i)\b`), "junior"},
}

// reOffice: a head office or department, not its head ("Genel Müdürlük Güvenlik
// Görevlisi").
var reOffice = regexp.MustCompile(`\b(genel )?mudurlu[kg]\w*`)

// noLevel: a field of work, and what some employers call everybody ("Member of
// Technical Staff, Software Engineer").
var noLevel = strings.NewReplacer("lead generation", " ", "member of technical staff", " ", "member of the technical staff", " ")

// reNoLevel: an administrator of systems, a trauma centre or trial phase, a drip,
// a home for the elderly and a scholar.
var reNoLevel = regexp.MustCompile(`\b(sistem|ag|network|veri ?tabani|sunucu) yonetici(si|leri)?\b|\bphase (i|ii|iii|iv)\b|\blevel (i|ii|iii|iv) trauma\b|` +
	`\biv (therapy|infusion|hydration|nurse|technician|certified)\b|\bsenior (living|citizens?)\b|\b(teaching|clinical|research|post-?doctoral) fellow\b`)

// ClassifySeniority guesses seniority from the title; internships and new
// grad roles are "intern" / "junior" regardless of title words.
func ClassifySeniority(title string, et model.EmploymentType) string {
	switch et {
	case model.EmploymentInternship:
		return "intern"
	case model.EmploymentNewGrad:
		return "junior"
	}
	t := reOffice.ReplaceAllString(reNoLevel.ReplaceAllString(noLevel.Replace(textnorm.Fold(title)), " "), " ")
	for _, s := range reSeniority {
		if s.re.MatchString(t) {
			return s.value // "" for the no-guess patterns
		}
	}
	return ""
}

var (
	policyOnce sync.Once
	policy     *bluemonday.Policy
)

// descriptionPolicy allows structural formatting and links only. No images,
// iframes, styles or classes: the description is rendered inside the app's
// webview, which has access to Go bindings, so nothing active may survive.
func descriptionPolicy() *bluemonday.Policy {
	policyOnce.Do(func() {
		p := bluemonday.NewPolicy()
		p.AllowElements("p", "br", "hr", "ul", "ol", "li", "strong", "b", "em", "i", "u",
			"h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "code",
			"table", "thead", "tbody", "tr", "th", "td", "dl", "dt", "dd", "section", "article", "div", "span", "sup", "sub")
		p.AllowAttrs("href").OnElements("a")
		p.AllowURLSchemes("http", "https", "mailto")
		p.RequireParseableURLs(true)
		p.RequireNoFollowOnLinks(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		policy = p
	})
	return policy
}

// SanitizeHTML returns description HTML that is safe to inject in the UI.
func SanitizeHTML(raw string) string {
	return strings.TrimSpace(descriptionPolicy().Sanitize(reOtherBlocks.ReplaceAllString(raw, "<${1}div>")))
}

var (
	strip = bluemonday.StrictPolicy()
	// reOtherBlocks: blocks the policy does not know; without them the words of
	// two blocks would be joined.
	reOtherBlocks = regexp.MustCompile(`(?i)<(/?)(?:main|summary|details|center|header|footer|aside|nav|figure|figcaption|address|form|fieldset|legend|caption)(?:\s[^>]*)?>`)
	reBlockTags   = regexp.MustCompile(`(?i)</?(p|br|hr|table|li|h[1-6]|div|tr|ul|ol|blockquote|pre|dl|dt|dd|section|article)[^>]*>`)
	reCellTags    = regexp.MustCompile(`(?i)</?t[dh][^>]*>`)
)

// htmlToText renders sanitized HTML as plain text with paragraph breaks.
func htmlToText(h string) string {
	h = reCellTags.ReplaceAllString(reBlockTags.ReplaceAllString(h, "\n"), " ")
	t := html.UnescapeString(strip.Sanitize(h))
	t = strings.ReplaceAll(t, " ", " ")
	lines := strings.Split(t, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = textnorm.Collapse(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
