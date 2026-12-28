package contract

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

var (
	reRemote = regexp.MustCompile(`\b(remote|uzaktan|anywhere|work from home|wfh|fully remote)\b`)
	// "Distributed" is a work mode only as a location; in a title it is a field
	// ("Distributed Systems").
	reDistributed = regexp.MustCompile(`\bdistributed\b`)
	reHybrid      = regexp.MustCompile(`\b(hybrid|hibrit)\b`)
)

// reHybridThing: what is hybrid is the work itself ("Hybrid Cloud Engineer").
var reHybridThing = regexp.MustCompile(`\bhybrid[ -](?:cloud|mobile|app|apps|application|applications|infrastructure|vehicle|vehicles|powertrain)\b`)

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
	s := textnorm.StripNotRemote(textnorm.Fold(location) + " " + reHybridThing.ReplaceAllString(textnorm.Fold(title), " "))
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
	"u.s.": "US", "u.s": "US", "u.s.a.": "US", "u.k.": "GB", "u.k": "GB", "scotland": "GB", "wales": "GB", "northern ireland": "GB",
	"luxembourg": "LU", "slovakia": "SK", "slovenia": "SI", "malta": "MT", "iceland": "IS", "liechtenstein": "LI", "monaco": "MC", "andorra": "AD",
	"albania": "AL", "bosnia and herzegovina": "BA", "bosnia": "BA", "north macedonia": "MK", "montenegro": "ME", "kosovo": "XK", "moldova": "MD", "belarus": "BY",
	"russia": "RU", "russian federation": "RU", "armenia": "AM", "kazakhstan": "KZ", "uzbekistan": "UZ", "turkmenistan": "TM", "kyrgyzstan": "KG", "tajikistan": "TJ", "mongolia": "MN",
	"china": "CN", "hong kong": "HK", "taiwan": "TW", "korea": "KR", "republic of korea": "KR", "vietnam": "VN", "viet nam": "VN", "thailand": "TH", "malaysia": "MY", "indonesia": "ID",
	"philippines": "PH", "the philippines": "PH", "cambodia": "KH", "laos": "LA", "myanmar": "MM", "pakistan": "PK", "bangladesh": "BD", "sri lanka": "LK", "nepal": "NP", "bhutan": "BT", "maldives": "MV", "afghanistan": "AF",
	"new zealand": "NZ", "fiji": "FJ", "papua new guinea": "PG",
	"iran": "IR", "iraq": "IQ", "syria": "SY", "lebanon": "LB", "jordan": "JO", "qatar": "QA", "kuwait": "KW", "bahrain": "BH", "oman": "OM", "yemen": "YE", "palestine": "PS",
	"morocco": "MA", "algeria": "DZ", "tunisia": "TN", "libya": "LY", "sudan": "SD", "ethiopia": "ET", "somalia": "SO", "kenya": "KE", "uganda": "UG", "tanzania": "TZ", "rwanda": "RW",
	"nigeria": "NG", "ghana": "GH", "senegal": "SN", "ivory coast": "CI", "cote d'ivoire": "CI", "cameroon": "CM", "angola": "AO", "zambia": "ZM", "zimbabwe": "ZW", "mozambique": "MZ", "namibia": "NA", "botswana": "BW",
	"south africa": "ZA", "mauritius": "MU", "madagascar": "MG", "mali": "ML", "benin": "BJ", "togo": "TG", "gabon": "GA", "malawi": "MW",
	"colombia": "CO", "chile": "CL", "peru": "PE", "ecuador": "EC", "bolivia": "BO", "paraguay": "PY", "uruguay": "UY", "venezuela": "VE",
	// Turkish names
	"almanya": "DE", "hollanda": "NL", "fransa": "FR", "ispanya": "ES", "portekiz": "PT", "italya": "IT", "isvicre": "CH", "avusturya": "AT", "belcika": "BE",
	"polonya": "PL", "cekya": "CZ", "macaristan": "HU", "romanya": "RO", "bulgaristan": "BG", "yunanistan": "GR", "isvec": "SE", "norvec": "NO", "danimarka": "DK", "finlandiya": "FI",
	"ingiltere": "GB", "birlesik krallik": "GB", "irlanda": "IE", "ukrayna": "UA", "rusya": "RU", "kibris": "CY", "kktc": "CY", "kuzey kibris": "CY", "kuzey kibris turk cumhuriyeti": "CY", "iskocya": "GB", "galler": "GB", "kuzey irlanda": "GB", "azerbaycan": "AZ", "gurcistan": "GE",
	"katar": "QA", "kuveyt": "KW", "suudi arabistan": "SA", "birlesik arap emirlikleri": "AE", "misir": "EG", "abd": "US", "amerika birlesik devletleri": "US", "kanada": "CA", "japonya": "JP", "cin": "CN", "hindistan": "IN",
	"costa rica": "CR", "panama": "PA", "guatemala": "GT", "honduras": "HN", "el salvador": "SV", "nicaragua": "NI", "dominican republic": "DO", "jamaica": "JM", "trinidad and tobago": "TT", "cuba": "CU", "haiti": "HT",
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
		if cc == "" || cityStates[cc] || last == "georgia" || slices.ContainsFunc(cityRegexp().FindAllString(textnorm.Fold(place), -1), func(c string) bool { return c != city }) {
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

// cityStates are countries whose name is a city as well: "Luxembourg / Brussels"
// names two wanted cities, "London, Hong Kong" two offices.
var cityStates = map[string]bool{"SG": true, "HK": true, "LU": true, "MC": true, "KW": true, "PA": true, "MT": true}

// reUSTown: "Lebanon, New Hampshire, United States" is a town.
var reUSTown = regexp.MustCompile(`^[^,/;|·]+,((?:[^,/;|·]+,)+)\s*(?:usa|us|abd|u\.s\.a?\.?|united states(?: of america)?)\s*$`)

// inUSTown: "Turkey, Romania, United States" is a list of countries.
func inUSTown(fl string) bool {
	m := reUSTown.FindStringSubmatch(fl)
	if m == nil {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(m[1], ","), ",") {
		part = strings.TrimSpace(part)
		if _, country := countryNames[reWorkMode.ReplaceAllString(part, "")]; country && part != "georgia" || part == "remote" || part == "hybrid" {
			return false
		}
	}
	return true
}

func countryOf(fl string) string {
	if inUSTown(fl) {
		return "US"
	}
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

// PlaceCountry returns the country of a preferred city, "" when unknown or when
// the home country has a town of that name.
func PlaceCountry(c, home string) string {
	if IsNamesake(c, model.HomeCountryOr(home)) {
		return ""
	}
	_, country := ResolvePlace(c, "", "")
	return country
}

// countryPart is a wanted place that is only a part of a country, with the larger
// cities in it and those known to lie elsewhere in that country. Postings mostly
// write "Glasgow, UK"; of any other city we do not know the part.
type countryPart struct {
	country string
	in, out []string
}

var (
	outsideScotland = []string{"london", "manchester", "birmingham", "leeds", "liverpool", "bristol", "sheffield", "nottingham", "leicester",
		"newcastle", "newcastle upon tyne", "cambridge", "oxford", "reading", "brighton", "southampton", "portsmouth", "coventry", "york", "milton keynes"}
	inScotland = []string{"edinburgh", "glasgow", "aberdeen", "dundee", "inverness", "stirling"}
	inWales    = []string{"cardiff", "swansea", "wrexham"}
	inUlster   = []string{"belfast", "derry", "londonderry", "lisburn"}
	// "England" and "İngiltere" are not among them: they mostly stand for all of it.
	countryParts = map[string]countryPart{
		"scotland":         {"GB", inScotland, slices.Concat(outsideScotland, inWales, inUlster)},
		"wales":            {"GB", inWales, slices.Concat(outsideScotland, inScotland, inUlster)},
		"northern ireland": {"GB", inUlster, slices.Concat(outsideScotland, inScotland, inWales)},
		"kktc":             {"CY", []string{"lefkosa", "girne", "gazimagusa", "magusa", "guzelyurt", "iskele", "kyrenia", "famagusta"}, []string{"limassol", "limasol", "larnaca", "larnaka", "paphos", "pafos", "baf", "ayia napa"}},
	}
)

// partNames are other names of the parts.
var partNames = map[string]string{
	"iskocya": "scotland", "galler": "wales", "kuzey irlanda": "northern ireland",
	"kuzey kibris": "kktc", "kuzey kibris turk cumhuriyeti": "kktc", "trnc": "kktc", "north cyprus": "kktc", "northern cyprus": "kktc",
	"turkish republic of northern cyprus": "kktc",
}

// CountryNamed returns the ISO-2 code of a country written out in Turkish or
// English, or "".
func CountryNamed(name string) string {
	k := textnorm.Key(name)
	return cmp.Or(countryNames[k], writtenCountries()[k])
}

// writtenCountries are the names of all countries in both languages. They are not in
// countryNames, which reads the texts of postings: "Jordan" and "Chad" are people too.
var writtenCountries = sync.OnceValue(func() map[string]string {
	m := map[string]string{"holland": "NL", "slovakya": "SK"}
	for _, names := range []display.Namer{display.Regions(language.Turkish), display.Regions(language.English)} {
		for a := 'A'; a <= 'Z'; a++ {
			for b := 'A'; b <= 'Z'; b++ {
				cc := string([]rune{a, b})
				if r, err := language.ParseRegion(cc); err == nil && r.IsCountry() && r.String() == cc && r.Canonicalize() == r { // not Rhodesia
					if k := textnorm.Key(names.Name(r)); k != "" && m[k] == "" {
						m[k] = cc
					}
				}
			}
		}
	}
	return m
})

// placeKey is the key of a wanted place in countryNames.
func placeKey(c string) string {
	return strings.TrimPrefix(strings.TrimSuffix(textnorm.Key(c), " geneli"), "tum ")
}

// PartsOf returns the parts of a country a wanted place stands for ("İskoçya",
// "Scotland, UK", "Scotland / Wales"). With a city before it the city is wanted.
func PartsOf(c string) []string {
	var parts []string
	for _, p := range strings.FieldsFunc(c, func(r rune) bool { return strings.ContainsRune(",/()|;", r) }) {
		k := placeKey(p)
		k = cmp.Or(partNames[k], k)
		if _, ok := countryParts[k]; ok {
			parts = append(parts, k)
		} else if len(parts) == 0 && k != "" && countryNames[k] == "" && ClassifyRemote("", p, "") == model.RemoteUnknown {
			return nil
		}
	}
	return parts
}

// PartCities returns the country of a part (see PartsOf), its larger cities and
// those known to lie elsewhere in that country.
func PartCities(part string) (country string, in, out []string) {
	p := countryParts[part]
	return p.country, p.in, p.out
}

// InPart reports a posting known to be in a part of a country, and one that may be.
// place is all it says of its cities: "London / Glasgow, UK" is in Scotland too.
func InPart(part, city, place, country string) (sure, maybe bool) {
	p, ok := countryParts[part]
	if !ok || city == "" || country != "" && country != p.country {
		return false, false
	}
	named := func(text string, cities []string) bool {
		text = " " + textnorm.Key(text) + " "
		return slices.ContainsFunc(cities, func(c string) bool { return strings.Contains(text, " "+c+" ") })
	}
	sure = named(city, p.in) || country != "" && named(place, p.in)
	return sure, sure || country != "" && !named(city, p.out)
}

// WholeCountry returns the country of a preferred place that names nothing else
// ("Almanya", "Tüm Türkiye"), or "".
func WholeCountry(c, home string) string {
	k := textnorm.Key(c)
	if len(PartsOf(c)) > 0 {
		return ""
	}
	if cc := countryNames[placeKey(c)]; cc != "" {
		return cc
	}
	if slices.Contains(model.Nationwide, k) {
		return model.HomeCountryOr(home)
	}
	return ""
}

// PlaceKeys returns the folded names a posting in the preferred city c may
// carry: the places c names, each in its other spellings. The inbox filter
// uses it too (the store's place filter), so that both find the same jobs.
func PlaceKeys(c, home string) []string {
	var out []string
	for _, part := range cityParts(c, home) {
		if k := textnorm.Key(part); k != "" {
			out = append(out, cityNames(k)...)
		}
	}
	return out
}

// cityParts returns a preferred city and, when it is written like an address
// ("Kadıköy / İstanbul", "İzmir, Türkiye", as CVs do), the places it names
// without the country. A Turkish address ends with the city, others with the
// region: "Austin, Texas" does not ask for the jobs in Houston.
func cityParts(c, home string) []string {
	out := []string{c}
	city, country := ResolvePlace(c, "", "")
	turkish := country == "TR" || country == "" && model.HomeCountryOr(home) == "TR"
	if city != "" { // "Kadıköy İstanbul", "Berlin or remote"
		out = append(out, city)
	}
	seps := ",/()|;"
	if turkish {
		seps += "-–"
	}
	parts := strings.FieldsFunc(c, func(r rune) bool { return strings.ContainsRune(seps, r) })
	if len(parts) < 2 {
		return out
	}
	// What follows the city is no other wanted place: a region, or a note in
	// brackets ("İstanbul (hibrit)"). A list ("İstanbul, Yalova") is.
	region := !strings.ContainsAny(c, "/;|") && (!turkish || city != "" && strings.Contains(c, "("))
	first := true
	for _, p := range parts {
		name, country := ResolvePlace(p, "", "")
		if k := textnorm.Key(p); len(k) < 3 || k == "merkez" || name == "" && (country != "" && !cityStates[country] || ClassifyRemote("", p, "") != model.RemoteUnknown) {
			continue // "DE", the centre of any province, a country, "hibrit"
		}
		if first || name != "" || !region {
			out = append(out, p)
		}
		first = false
	}
	return out
}

// cityAliases are the folded names of one city in Turkish, English and the
// local language: the board writes "Cologne", the user "Köln".
var cityAliases = [][]string{
	{"cologne", "koln"}, {"munich", "munchen", "munih"}, {"nuremberg", "nurnberg"}, {"vienna", "wien", "viyana"},
	{"london", "londra"}, {"rome", "roma"}, {"milan", "milano"}, {"florence", "firenze", "floransa"}, {"athens", "atina"},
	{"thessaloniki", "selanik"}, {"brussels", "bruksel", "bruxelles"}, {"antwerp", "antwerpen", "anvers"},
	{"the hague", "den haag", "lahey"}, {"geneva", "geneve", "genf", "cenevre"}, {"zurich", "zurih"},
	{"warsaw", "warszawa", "varsova"}, {"krakow", "cracow", "krakov"}, {"prague", "praha", "prag"}, {"budapest", "budapeste"},
	{"bucharest", "bucuresti", "bukres"}, {"belgrade", "beograd", "belgrad"}, {"sofia", "sofya"},
	{"copenhagen", "kopenhag"}, {"stockholm", "stokholm"}, {"lisbon", "lisboa", "lizbon"}, {"barcelona", "barselona"},
	{"moscow", "moskova"}, {"nicosia", "lefkosa"}, {"baku", "baki"}, {"cairo", "kahire"}, {"riyadh", "riyad"},
	{"frankfurt", "frankfurt am main"},
	// everyday and official names; a centre and its province
	{"sanliurfa", "urfa"}, {"gaziantep", "antep"}, {"kahramanmaras", "maras"}, {"afyonkarahisar", "afyon"},
	{"kocaeli", "izmit"}, {"sakarya", "adapazari"}, {"hatay", "antakya"},
}

// cityNames returns k with its names in other languages.
func cityNames(k string) []string {
	for _, names := range cityAliases {
		if slices.Contains(names, k) {
			return names
		}
	}
	return []string{k}
}
