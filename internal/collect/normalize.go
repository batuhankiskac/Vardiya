package collect

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/microcosm-cc/bluemonday"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Normalize turns a board posting into a stored Job: it sanitizes the
// description and derives employment type, remote mode, city, country,
// seniority and language. All keyword matching runs on textnorm.Fold output,
// so patterns below are ASCII lower case ("staj", "muhendis", "istanbul").
func Normalize(c model.Company, r sources.RawJob) model.Job {
	descHTML := SanitizeHTML(r.DescriptionHTML)
	descText := HTMLToText(descHTML)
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
	j.Remote = ClassifyRemote(title, loc, r.RemoteHint)
	j.City, j.Country = ResolvePlace(loc, r.CityHint, r.CountryHint)
	j.Language = DetectLanguage(title + " " + descText)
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
	j.Postings = []model.Posting{{Source: c.ATS, SourceID: r.SourceID, URL: r.URL, ApplyURL: r.ApplyURL, Active: true}}
	return j
}

// plainField cleans a one-line field.
func plainField(s string) string { return textnorm.Plain(s) }

// endOfDay moves a deadline that is a bare date (00:00 UTC) to the last second
// of that day, the form extraction and the user interface store too.
func endOfDay(ts string) string {
	t := model.ParseTime(ts)
	if t.IsZero() || !t.Equal(t.Truncate(24*time.Hour)) {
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

// ClassifyEmployment decides the employment type. Title keywords win for the
// early-career types (an "Intern" posting is often labelled "Full-time" by
// the board because it is a full-time internship); otherwise the board hint
// is used, unless the title says part-time or contract.
func ClassifyEmployment(title string, hint model.EmploymentType) model.EmploymentType {
	t := textnorm.Fold(title)
	switch {
	case reInternship.MatchString(t):
		return model.EmploymentInternship
	case reNewGrad.MatchString(t):
		return model.EmploymentNewGrad
	case hint == model.EmploymentInternship:
		return model.EmploymentInternship
	case rePartTime.MatchString(t):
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
	// Assistant titles name the boss's level, not the job's: no guess. A
	// "Yönetici Adayı" is a beginner.
	{regexp.MustCompile(`\b(yonetici asistan\w*|executive assistant|genel mudur asistan\w*|personal assistant|(yonetici|mudur|sef)\w* aday\w*)\b`), ""},
	// Values are the closed set intern|junior|mid|senior|lead|manager|director
	// (pipeline.SeniorityLevels, profile.SeniorityLevels). Staff/principal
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

// noLevel: a field of work, and what some employers call everybody ("Member of
// Technical Staff, Software Engineer").
var noLevel = strings.NewReplacer("lead generation", " ", "member of technical staff", " ", "member of the technical staff", " ")

// ClassifySeniority guesses seniority from the title; internships and new
// grad roles are "intern" / "junior" regardless of title words.
func ClassifySeniority(title string, et model.EmploymentType) string {
	switch et {
	case model.EmploymentInternship:
		return "intern"
	case model.EmploymentNewGrad:
		return "junior"
	}
	t := noLevel.Replace(textnorm.Fold(title))
	for _, s := range reSeniority {
		if s.re.MatchString(t) {
			return s.value // "" for the no-guess patterns
		}
	}
	return ""
}

var (
	reRemote = regexp.MustCompile(`\b(remote|uzaktan|anywhere|work from home|wfh|fully remote)\b`)
	// "Distributed" is a work mode only as a location; in a title it is a field
	// ("Distributed Systems").
	reDistributed = regexp.MustCompile(`\bdistributed\b`)
	reHybrid      = regexp.MustCompile(`\b(hybrid|hibrit)\b`)
)

// ClassifyRemote prefers an explicit hint, then keywords in location/title.
// A posting with a concrete location and no remote keyword stays "unknown"
// rather than "onsite": many boards omit the field, and claiming onsite would
// wrongly hide hybrid roles from a remote filter.
func ClassifyRemote(title, location string, hint model.Remote) model.Remote {
	if hint != "" && hint != model.RemoteUnknown {
		// Boards sometimes say onsite while the location says "Remote".
		if hint == model.RemoteOnsite && remoteLocation(location) {
			return model.RemoteRemote
		}
		return hint
	}
	s := textnorm.StripNotRemote(textnorm.Fold(location + " " + title))
	switch {
	case reHybrid.MatchString(s):
		return model.RemoteHybrid
	case reRemote.MatchString(s), remoteLocation(location):
		return model.RemoteRemote
	}
	return model.RemoteUnknown
}

func remoteLocation(location string) bool {
	l := textnorm.StripNotRemote(textnorm.Fold(location))
	return reRemote.MatchString(l) || reDistributed.MatchString(l)
}

type cityInfo struct {
	name    string // display name
	country string // ISO-2
}

// knownCities maps folded city names (and common alternate spellings) to a
// display name and country. Turkish cities first: they matter most here.
var knownCities = map[string]cityInfo{
	"istanbul": {"İstanbul", "TR"}, "ankara": {"Ankara", "TR"}, "izmir": {"İzmir", "TR"},
	"bursa": {"Bursa", "TR"}, "antalya": {"Antalya", "TR"}, "kocaeli": {"Kocaeli", "TR"},
	"gebze": {"Gebze", "TR"}, "eskisehir": {"Eskişehir", "TR"}, "konya": {"Konya", "TR"},
	"adana": {"Adana", "TR"}, "kayseri": {"Kayseri", "TR"}, "gaziantep": {"Gaziantep", "TR"},
	"trabzon": {"Trabzon", "TR"}, "mersin": {"Mersin", "TR"}, "sakarya": {"Sakarya", "TR"},
	"tekirdag": {"Tekirdağ", "TR"}, "denizli": {"Denizli", "TR"}, "manisa": {"Manisa", "TR"},
	"samsun": {"Samsun", "TR"}, "diyarbakir": {"Diyarbakır", "TR"}, "edirne": {"Edirne", "TR"},
	"london": {"London", "GB"}, "manchester": {"Manchester", "GB"}, "edinburgh": {"Edinburgh", "GB"},
	"dublin": {"Dublin", "IE"}, "berlin": {"Berlin", "DE"}, "munich": {"Munich", "DE"}, "munchen": {"Munich", "DE"},
	"hamburg": {"Hamburg", "DE"}, "frankfurt": {"Frankfurt", "DE"}, "cologne": {"Cologne", "DE"}, "koln": {"Cologne", "DE"}, "dusseldorf": {"Düsseldorf", "DE"},
	"amsterdam": {"Amsterdam", "NL"}, "rotterdam": {"Rotterdam", "NL"}, "utrecht": {"Utrecht", "NL"},
	"paris": {"Paris", "FR"}, "lyon": {"Lyon", "FR"}, "brussels": {"Brussels", "BE"},
	"barcelona": {"Barcelona", "ES"}, "madrid": {"Madrid", "ES"}, "valencia": {"Valencia", "ES"},
	"lisbon": {"Lisbon", "PT"}, "lisboa": {"Lisbon", "PT"}, "porto": {"Porto", "PT"},
	"milan": {"Milan", "IT"}, "milano": {"Milan", "IT"}, "rome": {"Rome", "IT"},
	"zurich": {"Zurich", "CH"}, "geneva": {"Geneva", "CH"}, "vienna": {"Vienna", "AT"}, "wien": {"Vienna", "AT"},
	"warsaw": {"Warsaw", "PL"}, "krakow": {"Kraków", "PL"}, "wroclaw": {"Wrocław", "PL"}, "gdansk": {"Gdańsk", "PL"},
	"prague": {"Prague", "CZ"}, "budapest": {"Budapest", "HU"}, "bucharest": {"Bucharest", "RO"}, "cluj napoca": {"Cluj-Napoca", "RO"},
	"sofia": {"Sofia", "BG"}, "athens": {"Athens", "GR"}, "belgrade": {"Belgrade", "RS"}, "zagreb": {"Zagreb", "HR"},
	"stockholm": {"Stockholm", "SE"}, "gothenburg": {"Gothenburg", "SE"}, "copenhagen": {"Copenhagen", "DK"},
	"oslo": {"Oslo", "NO"}, "helsinki": {"Helsinki", "FI"}, "tallinn": {"Tallinn", "EE"}, "riga": {"Riga", "LV"}, "vilnius": {"Vilnius", "LT"},
	"kyiv": {"Kyiv", "UA"}, "limassol": {"Limassol", "CY"}, "nicosia": {"Nicosia", "CY"}, "lefkosa": {"Lefkoşa", "CY"},
	"tel aviv": {"Tel Aviv", "IL"}, "dubai": {"Dubai", "AE"}, "abu dhabi": {"Abu Dhabi", "AE"}, "riyadh": {"Riyadh", "SA"},
	"cairo": {"Cairo", "EG"}, "baku": {"Baku", "AZ"}, "tbilisi": {"Tbilisi", "GE"},
	"new york": {"New York", "US"}, "nyc": {"New York", "US"}, "san francisco": {"San Francisco", "US"}, "seattle": {"Seattle", "US"},
	"austin": {"Austin", "US"}, "boston": {"Boston", "US"}, "chicago": {"Chicago", "US"}, "los angeles": {"Los Angeles", "US"},
	"denver": {"Denver", "US"}, "atlanta": {"Atlanta", "US"}, "mountain view": {"Mountain View", "US"}, "palo alto": {"Palo Alto", "US"},
	"toronto": {"Toronto", "CA"}, "vancouver": {"Vancouver", "CA"}, "montreal": {"Montreal", "CA"},
	"singapore": {"Singapore", "SG"}, "tokyo": {"Tokyo", "JP"}, "seoul": {"Seoul", "KR"}, "sydney": {"Sydney", "AU"}, "melbourne": {"Melbourne", "AU"},
	"bangalore": {"Bangalore", "IN"}, "bengaluru": {"Bangalore", "IN"}, "hyderabad": {"Hyderabad", "IN"}, "pune": {"Pune", "IN"},
	"sao paulo": {"São Paulo", "BR"}, "são paulo": {"São Paulo", "BR"}, "mexico city": {"Mexico City", "MX"}, "buenos aires": {"Buenos Aires", "AR"},
}

// countryNames maps folded country names / codes to ISO-2.
var countryNames = map[string]string{
	"turkey": "TR", "turkiye": "TR", "tr": "TR", "tur": "TR",
	"united kingdom": "GB", "uk": "GB", "england": "GB", "gb": "GB", "great britain": "GB",
	"ireland": "IE", "germany": "DE", "deutschland": "DE", "netherlands": "NL", "the netherlands": "NL",
	"france": "FR", "spain": "ES", "portugal": "PT", "italy": "IT", "switzerland": "CH", "austria": "AT",
	"poland": "PL", "czech republic": "CZ", "czechia": "CZ", "hungary": "HU", "romania": "RO", "bulgaria": "BG",
	"greece": "GR", "serbia": "RS", "croatia": "HR", "sweden": "SE", "denmark": "DK", "norway": "NO", "finland": "FI",
	"estonia": "EE", "latvia": "LV", "lithuania": "LT", "ukraine": "UA", "cyprus": "CY", "israel": "IL",
	"united arab emirates": "AE", "uae": "AE", "saudi arabia": "SA", "egypt": "EG", "azerbaijan": "AZ", "georgia": "GE",
	"united states": "US", "united states of america": "US", "usa": "US", "us": "US", "canada": "CA",
	"singapore": "SG", "japan": "JP", "south korea": "KR", "australia": "AU", "india": "IN", "brazil": "BR",
	"mexico": "MX", "argentina": "AR", "belgium": "BE",
}

// CityName returns the spelling the boards' cities are stored with ("Istanbul"
// is "İstanbul"), or name itself for a city that is not in the list.
func CityName(name string) string {
	if ci, ok := knownCities[textnorm.Fold(strings.TrimSpace(name))]; ok {
		return ci.name
	}
	return name
}

var cityPatterns struct {
	once sync.Once
	re   *regexp.Regexp
}

func cityRegexp() *regexp.Regexp {
	cityPatterns.once.Do(func() {
		names := make([]string, 0, len(knownCities))
		for k := range knownCities {
			names = append(names, regexp.QuoteMeta(k))
		}
		// Longest first so "new york" wins over shorter overlaps.
		sortByLenDesc(names)
		cityPatterns.re = regexp.MustCompile(`\b(` + strings.Join(names, "|") + `)\b`)
	})
	return cityPatterns.re
}

func sortByLenDesc(s []string) {
	for i := 1; i < len(s); i++ {
		for k := i; k > 0 && (len(s[k]) > len(s[k-1]) || (len(s[k]) == len(s[k-1]) && s[k] < s[k-1])); k-- {
			s[k], s[k-1] = s[k-1], s[k]
		}
	}
}

// ResolvePlace returns (city, ISO-2 country) from the location text and the
// board's hints. The first known city in the location text wins; the board's
// city hint is used (title-cased) when nothing is recognised. The country is
// the hint if it can be resolved, else the city's country, else a country
// name found in the text.
func ResolvePlace(location, cityHint, countryHint string) (city, country string) {
	country = resolveCountry(countryHint)
	fl := textnorm.Fold(location)
	if m := cityRegexp().FindString(fl); m != "" {
		ci := knownCities[m]
		city = ci.name
		// "Remote - Germany / Istanbul": the hint belongs to the first place.
		first, _, more := strings.Cut(fl, " / ")
		if country == "" || more && countryIn(first) == country && !cityRegexp().MatchString(first) {
			country = ci.country
			if name, cc := countryAfter(location, m); cc != "" && cc != ci.country { // "Dublin, OH, United States"
				city, country = name, cc
			}
		}
	} else if h := textnorm.Fold(strings.TrimSpace(cityHint)); h != "" {
		if ci, ok := knownCities[h]; ok {
			city = ci.name
			if country == "" {
				country = ci.country
			}
		} else {
			city = titleCase(strings.TrimSpace(cityHint), country == "TR")
		}
	}
	if country == "" {
		country = countryIn(fl)
	}
	return city, country
}

// countryAfter returns the country written at the end of the place that names
// the folded city, with the name of that place: the "Porto" of "Porto Alegre,
// Brazil" is not the known city.
func countryAfter(location, city string) (name, country string) {
	for _, place := range strings.FieldsFunc(strings.ReplaceAll(location, " / ", ";"), func(r rune) bool { return r == ';' || r == '|' }) {
		for n, cc := range namesakes {
			if strings.HasPrefix(n, city+",") && strings.HasSuffix(textnorm.Fold(strings.TrimSpace(place)), n) {
				return knownCities[city].name, cc
			}
		}
		parts := strings.Split(place, ",")
		last := textnorm.Fold(strings.TrimSpace(parts[len(parts)-1]))
		if len(parts) < 2 || !strings.Contains(textnorm.Fold(place), city) {
			continue
		}
		cc := countryNames[last]
		if cc == "" || last == "georgia" || slices.ContainsFunc(cityRegexp().FindAllString(textnorm.Fold(place), -1), func(c string) bool { return c != city }) {
			return "", "" // a state of the US, or several places
		}
		for _, p := range parts[:len(parts)-1] {
			f := textnorm.Fold(strings.TrimSpace(p))
			if countryNames[f] != "" && !(f == "georgia" && cc == "US") || strings.Contains(f, " or ") || strings.Contains(f, " veya ") {
				return "", ""
			}
			if name == "" && strings.Contains(f, city) {
				if strings.Contains(p, "/") {
					return "", ""
				}
				name = knownCities[city].name
				if strings.HasPrefix(f, city+" ") || strings.HasSuffix(f, " "+city) && !rePlacePrefix.MatchString(f) {
					name = titleCase(strings.TrimSpace(p), cc == "TR")
				}
			}
		}
		return name, cc
	}
	return "", ""
}

// namesakes are towns of the US and Canada, as their boards write them, with
// the name of a known city. Only these pairs: "Milano, MI", "Madrid, MD" and
// "Utrecht, UT" are no US states.
var namesakes = map[string]string{
	"athens, ga": "US", "athens, oh": "US", "dublin, ca": "US", "dublin, ga": "US", "dublin, oh": "US",
	"geneva, il": "US", "geneva, ny": "US", "london, on": "CA", "manchester, ct": "US", "manchester, nh": "US",
	"melbourne, fl": "US", "paris, tx": "US", "rome, ga": "US", "rome, ny": "US", "valencia, ca": "US",
	"vancouver, wa": "US", "vienna, va": "US",
}

// IsNamesake reports whether a town of country cc has the name of the known
// city: for somebody in the US "Manchester" may be the one in New Hampshire.
func IsNamesake(city, cc string) bool {
	k := textnorm.Fold(strings.TrimSpace(city)) + ","
	for n, country := range namesakes {
		if country == cc && strings.HasPrefix(n, k) {
			return true
		}
	}
	return false
}

// rePlacePrefix: words before a city that are no part of its name.
var rePlacePrefix = regexp.MustCompile(`^(office|greater|central|downtown|remote|hybrid|onsite|near|in|city of|metro|north|south|east|west)\b`)

// reWorkMode: the work mode written before or after a country.
var reWorkMode = regexp.MustCompile(`^(fully )?(remote|hybrid|uzaktan|hibrit)( (in|within|from))?:?( the)? |,? (remote|hybrid|only|based)$`)

// countryIn finds a country name in folded location text.
func countryIn(fl string) string {
	if cc := countryOf(fl); cc != "" || !strings.Contains(fl, "·") {
		return cc
	}
	return countryOf(strings.ReplaceAll(fl, "·", ";")) // "Remote · USA Only", as the feeds are written
}

func countryOf(fl string) string {
	for _, part := range strings.FieldsFunc(fl, func(r rune) bool {
		return r == ',' || r == '/' || r == '(' || r == ')' || r == ';' || r == '-' || r == '|'
	}) {
		// "Remote - US", "US Remote", "Remote in Canada"
		if cc, ok := countryNames[reWorkMode.ReplaceAllString(strings.TrimSpace(part), "")]; ok {
			return cc
		}
	}
	return ""
}

func resolveCountry(hint string) string {
	h := textnorm.Fold(strings.TrimSpace(hint))
	if h == "" {
		return ""
	}
	if cc, ok := countryNames[h]; ok {
		return cc
	}
	if len(h) == 2 {
		return strings.ToUpper(h)
	}
	return ""
}

func titleCase(s string, turkish bool) string {
	lower, upper := strings.ToLower, strings.ToUpper
	if turkish {
		lower = func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
		upper = func(s string) string { return strings.ToUpperSpecial(unicode.TurkishCase, s) }
	}
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(lower(w))
		if len(r) > 0 {
			r[0] = []rune(upper(string(r[0])))[0]
		}
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// DetectLanguage is a cheap tr/en guess: Turkish-only letters and common
// Turkish function words versus English ones. Good enough for a filter chip;
// v0.2 extraction may overwrite it.
func DetectLanguage(text string) string {
	if len(text) > 4000 {
		text = text[:4000]
	}
	lower := strings.ToLower(text)
	tr := strings.Count(lower, "ı") + strings.Count(lower, "ş") + strings.Count(lower, "ğ")
	for _, w := range []string{" ve ", " ile ", " için ", " bir ", " olarak ", " deneyim", " sahip "} {
		tr += 3 * strings.Count(lower, w)
	}
	en := 0
	for _, w := range []string{" the ", " and ", " with ", " you ", " our ", " for ", " experience"} {
		en += 3 * strings.Count(lower, w)
	}
	switch {
	case tr == 0 && en == 0:
		return "other"
	case tr > en:
		return "tr"
	default:
		return "en"
	}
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

// HTMLToText renders sanitized HTML as plain text with paragraph breaks.
func HTMLToText(h string) string {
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
