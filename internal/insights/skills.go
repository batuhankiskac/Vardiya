// Package insights turns the job pool into answers for the "İçgörüler" screen:
// which skills the market asks for (and which of them the profile lacks),
// market counts, learning plans for missing skills and the company card.
//
// Invariants:
//   - Skill demand, trends and market counts are pure code over stored
//     extraction results; no LLM is involved. Only learning plans call a model,
//     and they are labelled as suggestions in the UI.
//   - A skill is identified by its normalized key (Normalizer.Key), never by
//     the spelling a posting used.
package insights

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// builtinGroups are the curated alias groups; the first entry is the display
// name. Every member (including the first) maps to the group.
var builtinGroups = [][]string{
	{"JavaScript", "JS", "ECMAScript", "ES6", "Java Script"},
	{"TypeScript", "TS"},
	{"Kubernetes", "K8s", "K8"},
	{"PostgreSQL", "Postgres", "psql"},
	{"Go", "Golang", "Go lang"},
	{"C++", "cpp", "c plus plus"},
	{"C#", "csharp", "c sharp"},
	{"Node.js", "NodeJS", "Node", "Node JS"},
	{"React", "React.js", "ReactJS"},
	{"Vue.js", "Vue", "VueJS"},
	{"Angular", "AngularJS", "Angular.js"},
	{"Next.js", "NextJS", "Next"},
	{"Express", "Express.js", "ExpressJS"},
	{"Spring Boot", "Spring", "SpringBoot", "Spring Framework"},
	{".NET", "dotnet", ".NET Core", "ASP.NET", "ASP.NET Core"},
	{"Machine Learning", "ML", "Makine Öğrenmesi", "Makine Öğrenimi"},
	{"Deep Learning", "DL", "Derin Öğrenme"},
	{"Artificial Intelligence", "AI", "Yapay Zeka"},
	{"Natural Language Processing", "NLP", "Doğal Dil İşleme"},
	{"Computer Vision", "Görüntü İşleme", "CV"},
	{"CI/CD", "CICD", "CI CD", "Continuous Integration", "Continuous Delivery"},
	{"REST", "REST API", "REST APIs", "RESTful", "RESTful API", "RESTful APIs"},
	{"AWS", "Amazon Web Services"},
	{"Google Cloud", "GCP", "Google Cloud Platform"},
	{"Azure", "Microsoft Azure"},
	{"MongoDB", "Mongo"},
	{"SQL", "Structured Query Language"},
	{"Git", "Git Version Control", "Versiyon Kontrol"},
	{"Python", "Python3", "Python 3"},
	{"scikit-learn", "sklearn", "Scikit Learn"},
	{"TensorFlow", "TF"},
	{"PyTorch", "Torch"},
	{"HTML", "HTML5"},
	{"CSS", "CSS3"},
	{"Tailwind CSS", "Tailwind"},
	{"Power BI", "PowerBI"},
	{"Excel", "Microsoft Excel", "MS Excel"},
	{"OOP", "Object Oriented Programming", "Object-Oriented Programming", "Nesne Yönelimli Programlama"},
	{"Data Structures", "Veri Yapıları", "Data Structures and Algorithms", "DSA"},
	{"Docker", "Containerization", "Docker Compose"},
	{"Linux", "GNU/Linux"},
	{"GraphQL", "Graph QL"},
	{"Kotlin", "Kotlin Android"},
	{"Swift", "SwiftUI"},
	{"Redis", "Redis Cache"},
	{"Terraform", "Infrastructure as Code", "IaC"},
	{"Agile", "Scrum", "Agile/Scrum", "Çevik"},
	// General professional groups (any field, TR/EN spellings).
	{"SAP", "SAP ERP", "SAP S/4HANA", "SAP FI", "SAP MM", "SAP SD"},
	{"Logo", "Logo Tiger", "Logo Go", "Logo Yazılım"},
	{"ERP", "ERP Sistemleri", "Enterprise Resource Planning", "Kurumsal Kaynak Planlama"},
	{"CRM", "Customer Relationship Management", "Müşteri İlişkileri Yönetimi"},
	{"Microsoft Office", "MS Office", "Office 365", "Microsoft 365", "Office Programları"},
	{"İSG", "OHS", "İş Sağlığı ve Güvenliği", "Occupational Health and Safety", "İş Güvenliği"},
	{"Hasta Bakımı", "Patient Care", "Hasta bakım"},
	{"İlk Yardım", "First Aid", "İlkyardım"},
	{"Müşteri İlişkileri", "Customer Relations", "Customer Relationship"},
	{"Müşteri Hizmetleri", "Customer Service", "Müşteri Hizmeti"},
	{"Ön Muhasebe", "Bookkeeping", "Pre-accounting"},
	{"Genel Muhasebe", "General Accounting", "Muhasebe", "Accounting"},
	{"Bordro", "Payroll", "Bordrolama"},
	{"Stok Yönetimi", "Inventory Management", "Stock Management", "Stok Takibi"},
	{"Satış", "Sales", "Satış Becerisi"},
	{"B Sınıfı Ehliyet", "B Sınıfı Sürücü Belgesi", "B Ehliyet", "Ehliyet B", "Driving Licence B", "Class B Driving Licence", "Driver's License"},
	{"Forklift", "Forklift Operatörlüğü", "Forklift Ehliyeti", "Forklift Operation"},
	{"HACCP", "Gıda Güvenliği", "Food Safety"},
	{"AutoCAD", "Auto CAD"},
	{"Sınıf Yönetimi", "Classroom Management"},
}

// languageGroups: postings list languages among the skills.
var languageGroups = [][]string{
	{"İngilizce", "English"},
	{"Almanca", "German", "Deutsch"},
	{"Fransızca", "French"},
	{"İspanyolca", "Spanish"},
	{"İtalyanca", "Italian"},
	{"Rusça", "Russian"},
	{"Arapça", "Arabic"},
	{"Çince", "Chinese", "Mandarin"},
	{"Japonca", "Japanese"},
	{"Korece", "Korean"},
	{"Portekizce", "Portuguese"},
	{"Hollandaca", "Dutch", "Felemenkçe"},
	{"Türkçe", "Turkish"},
	{"Farsça", "Persian"},
	{"Yunanca", "Greek"},
	{"Ukraynaca", "Ukrainian"},
	{"Lehçe", "Polish"},
	{"Romence", "Romanian"},
	{"Bulgarca", "Bulgarian"},
	{"İsveççe", "Swedish"},
	{"Danca", "Danish"},
	{"Norveççe", "Norwegian"},
	{"Fince", "Finnish"},
	{"Çekçe", "Czech"},
	{"Slovakça", "Slovak"},
	{"Slovence", "Slovenian", "Slovene"},
	{"Macarca", "Hungarian"},
	{"Sırpça", "Serbian"},
	{"Hırvatça", "Croatian"},
	{"Boşnakça", "Bosnian"},
	{"Arnavutça", "Albanian"},
	{"Makedonca", "Macedonian"},
	{"Azerice", "Azerbaijani", "Azerbaycanca"},
	{"Gürcüce", "Georgian"},
	{"Ermenice", "Armenian"},
	{"Kürtçe", "Kurdish"},
	{"İbranice", "Hebrew"},
	{"Hintçe", "Hindi"},
	{"Urduca", "Urdu"},
	{"Kazakça", "Kazakh"},
	{"Özbekçe", "Uzbek"},
}

// reLevelWord: "Fluent English", "İyi derecede İngilizce", "English language skills".
var reLevelWord = regexp.MustCompile(`^(fluent|fluency|native|bilingual|business|professional|proficient|proficiency|conversational|working|intermediate|upper|advanced|basic|excellent|very|good|strong|full|level|languages?|skills?|knowledge|speakers?|speaking|written|spoken|verbal|oral|command|in|of|and|cok|iyi|ileri|orta|temel|akici|mukemmel|ana|anadil\w*|dil\w*|derece\w*|duzey\w*|seviye\w*|bilgisi|bilen|konusma|yazma|yazili|sozlu|ve|[abc][12])$`)

// languageOf is the group of the language a text names with its level only.
func (n *Normalizer) languageOf(s string) string {
	left := ""
	for _, w := range strings.FieldsFunc(textnorm.Fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if reLevelWord.MatchString(w) {
			continue
		}
		if left != "" {
			return "" // "English teacher"
		}
		left = w
	}
	if g := n.groupOf[spellKey(left)]; left != "" && n.language[g] {
		return g
	}
	return ""
}

// Canon is one normalized skill occurrence.
type Canon struct {
	Key     string `json:"key"`
	Display string `json:"display"`
	Known   bool   `json:"known"` // the key belongs to an alias group
}

// Normalizer maps raw skill spellings to canonical keys. Build it with the
// profile's skill aliases so a user alias such as "Golang" also matches "Go".
type Normalizer struct {
	groupOf  map[string]string // spelling key -> group key
	display  map[string]string // group key -> display name
	language map[string]bool   // group keys of languages
}

// NewNormalizer builds a normalizer from the built-in table plus extra groups
// (first entry = display name). An extra group that shares a spelling with an
// existing group is merged into it instead of creating a second identity.
func NewNormalizer(extra ...[]string) *Normalizer {
	n := &Normalizer{groupOf: map[string]string{}, display: map[string]string{}, language: map[string]bool{}}
	for _, g := range builtinGroups {
		n.add(g)
	}
	for _, g := range languageGroups {
		n.add(slices.Concat(g, textnorm.LanguageNames(g[0], "tr"), textnorm.LanguageNames(g[0], "en")))
		n.language[n.groupOf[spellKey(g[0])]] = true
	}
	for _, g := range extra {
		n.add(g)
	}
	return n
}

// Plain is the skill a posting names, without filler such as "ileri düzey" or "skills".
func Plain(raw string) string { return clean(raw) }

// Remark reports brackets that say more than a level: "Python (Django, Flask)".
func Remark(raw string) bool {
	for _, b := range reBrackets.FindAllString(raw, -1) {
		for _, w := range strings.FieldsFunc(textnorm.Fold(b), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if !reLevelWord.MatchString(w) {
				return true
			}
		}
	}
	return false
}

// Language reports whether the skill with this key is a spoken language.
func (n *Normalizer) Language(key string) bool { return n.language[key] }

// Names are all the names of the skill with this key, for a search in a text.
func (n *Normalizer) Names(key string) []string {
	return append(n.spellings(key), key, n.display[key])
}

// spellings are the other keys that lead to the group key.
func (n *Normalizer) spellings(key string) (out []string) {
	for k, g := range n.groupOf {
		if g == key && k != key {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func (n *Normalizer) add(group []string) {
	var keys []string
	for _, s := range group {
		if k := spellKey(s); k != "" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	target := ""
	for _, k := range keys {
		if g, ok := n.groupOf[k]; ok {
			target = g
			break
		}
	}
	if target == "" {
		target = keys[0]
		n.display[target] = strings.TrimSpace(group[0])
	}
	for _, k := range keys {
		// "HTML/CSS" with both as aliases spans two groups: they stay apart.
		if _, ok := n.groupOf[k]; !ok {
			n.groupOf[k] = target
		}
	}
}

// spellKey folds a spelling to letters, digits, '+' and '#': "Node.js",
// "node js" and "NodeJS" all become "nodejs"; "C++" keeps its pluses so it
// stays different from "C".
func spellKey(s string) string {
	s = textnorm.Fold(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var noisePrefixes = []string{"experience with ", "knowledge of ", "proficiency in ", "familiarity with ", "strong ", "good ", "basic ", "advanced ", "solid ", "understanding of ",
	"ileri duzey ", "ileri duzeyde ", "ileri seviye ", "ileri seviyede ", "orta duzey ", "orta duzeyde ", "orta seviye ", "orta seviyede ", "iyi derecede ", "iyi duzeyde ", "iyi seviyede "}

// reNamed: here "basic", "advanced" and "good" are part of the name.
var reNamed = regexp.MustCompile(`^(basic|advanced|good) (([a-z]+ ){0,2}life support|(manufacturing|clinical|laboratory|distribution|hygiene|agricultural|documentation|pharmacy) practices?|food hygiene)\b`)

var noiseSuffixes = []string{" experience", " knowledge", " skills", " bilgisi", " tecrubesi", " deneyimi", " becerisi", " becerileri", " hakimiyeti", " kullanimi"}

// clean strips parenthesised remarks and filler words around a skill.
func clean(raw string) string {
	var b strings.Builder
	depth := 0
	for _, r := range raw {
		switch {
		case r == '(' || r == '[':
			depth++
		case (r == ')' || r == ']') && depth > 0:
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	// Folded rune by rune: lower-casing "İ" as a string changes its length.
	rs := []rune(s)
	low := make([]rune, len(rs))
	for i, r := range rs {
		if low[i] = unicode.ToLower(r); unicode.IsLetter(r) {
			if f := []rune(textnorm.Fold(string(r))); len(f) == 1 {
				low[i] = f[0]
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range noisePrefixes {
			if n := len([]rune(p)); len(low) > n && string(low[:n]) == p && !reNamed.MatchString(string(low)) {
				rs, low, changed = rs[n:], low[n:], true
			}
		}
		for _, p := range noiseSuffixes {
			if n := len([]rune(p)); len(low) > n && string(low[len(low)-n:]) == p {
				rs, low, changed = rs[:len(rs)-n], low[:len(low)-n], true
			}
		}
	}
	s = string(rs)
	return strings.Trim(s, " .:-–—*•")
}

// splitters separate several skills lumped into one string. "," and ";" always
// split; the others only when every part is a known skill (so "R&D" and
// "CI/CD" stay whole).
var hardSplit = strings.NewReplacer(";", ",", "\n", ",", "•", ",")

// reBrackets is a remark in brackets, whose commas do not separate skills.
var reBrackets = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]`)

// Canon normalizes one raw extraction entry into zero or more skills.
func (n *Normalizer) Canon(raw string) []Canon {
	var out []Canon
	for _, part := range strings.Split(hardSplit.Replace(reBrackets.ReplaceAllString(raw, " ")), ",") {
		part = clean(part)
		if part == "" {
			continue
		}
		if c, ok := n.one(part); ok {
			out = append(out, c)
			continue
		}
		if sub := n.softSplit(part); len(sub) > 1 {
			out = append(out, sub...)
			continue
		}
		out = append(out, n.unknown(part))
	}
	return out
}

func (n *Normalizer) one(s string) (Canon, bool) {
	k := spellKey(s)
	if g, ok := n.groupOf[k]; ok {
		return Canon{Key: g, Display: n.display[g], Known: true}, true
	}
	if g := n.languageOf(s); g != "" {
		return Canon{Key: g, Display: n.display[g], Known: true}, true
	}
	return Canon{}, false
}

func (n *Normalizer) unknown(s string) Canon {
	k := spellKey(s)
	if k == "" {
		k = strings.ToLower(s)
	}
	return Canon{Key: k, Display: s}
}

func (n *Normalizer) softSplit(s string) []Canon {
	parts := []string{s}
	for _, sep := range []string{"/", " & ", " and ", " ve "} {
		var next []string
		for _, p := range parts {
			next = append(next, strings.Split(p, sep)...)
		}
		parts = next
	}
	if len(parts) < 2 {
		return nil
	}
	var out []Canon
	for _, p := range parts {
		c, ok := n.one(clean(p))
		if !ok {
			return nil
		}
		out = append(out, c)
	}
	return out
}

// Key returns the canonical key of one skill name (the first when the string
// lumps several). "" for empty input.
func (n *Normalizer) Key(raw string) string {
	cs := n.Canon(raw)
	if len(cs) == 0 {
		return ""
	}
	return cs[0].Key
}

var (
	reNoCar       = regexp.MustCompile(`^(a[12m]?|m|f|g|motosiklet\w*|motorcycles?|motorbikes?|mopeds?|traktor\w*|tractors?)$`)
	reClassFiller = regexp.MustCompile(`^(ve|veya|ile|and|or|sinif\w*|class(es)?|categor(y|ies)|kategori\w*|ehliyet\w*|licen[cs]es?)$`)
)

// noCarClass reports whether the classes of a licence are all for motorcycles or
// tractors. The field is free text: "Full UK" is a car licence.
func noCarClass(class string) bool {
	found := false
	for _, w := range strings.FieldsFunc(textnorm.Fold(class), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if reNoCar.MatchString(w) {
			found = true
		} else if !reClassFiller.MatchString(w) {
			return false
		}
	}
	return found
}

// ProfileSkills maps canonical skill keys to the profile fact IDs that prove
// them: skill entries (name and aliases), languages, certificates, licences and technologies named in bullets and
// projects. n must already contain the profile's alias groups
// (see ProfileGroups).
func ProfileSkills(p *profile.Profile, n *Normalizer) map[string][]string {
	out := map[string][]string{}
	add := func(name, id string) {
		for _, c := range n.Canon(name) {
			for _, have := range out[c.Key] {
				if have == id {
					goto next
				}
			}
			out[c.Key] = append(out[c.Key], id)
		next:
		}
	}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			add(s.Name, s.ID)
			add(s.NameEN, s.ID)
			add(s.NameTR, s.ID)
			for _, a := range s.Aliases {
				add(a, s.ID)
			}
		}
	}
	for _, l := range p.Languages {
		add(l.Language, l.ID)
	}
	for _, c := range p.Certifications {
		for _, name := range []string{c.Name, c.NameEN, c.NameTR} {
			add(name, c.ID)
			add(reCertWord.ReplaceAllString(name, ""), c.ID)
		}
	}
	for _, l := range p.Licences {
		if l.Class != "" && isDrivingName(l.Name+" "+l.NameEN) && noCarClass(l.Class) {
			// "Driver's License" alone means a car; this one is for a motorcycle or tractor.
			add(l.ClassCode()+" sınıfı ehliyet", l.ID)
			continue
		}
		add(l.Name, l.ID)
		if l.NameEN != "" {
			add(l.NameEN, l.ID)
		}
		add(l.NameTR, l.ID)
		if l.Class != "" && isDrivingName(l.Name+" "+l.NameEN) {
			// "Sürücü belgesi" class "B" proves "B sınıfı ehliyet".
			for _, code := range classCodes(l.ClassCode()) {
				add(code+" sınıfı ehliyet", l.ID)
			}
		}
		if isRoadLicence(l.Name) || isRoadLicence(l.NameEN) || isRoadLicence(l.NameTR) {
			for _, other := range []string{"Ehliyet", "Sürücü belgesi", "Driving licence", "Driving license", "Driver's licence"} {
				add(other, l.ID)
			}
		}
	}
	for _, e := range p.Experience {
		for _, b := range e.Bullets {
			for _, t := range b.Tech {
				add(t, b.ID)
			}
		}
	}
	for _, e := range p.Projects {
		for _, t := range e.Tech {
			add(t, e.ID)
		}
		for _, b := range e.Bullets {
			for _, t := range b.Tech {
				add(t, b.ID)
			}
		}
	}
	return out
}

var (
	reCertWord = regexp.MustCompile(`(?i)\s+(sertifikası|belgesi|certificate|certification)$`)
	// "Ekskavatör ehliyeti" and "Provisional driving licence" are no driving licences.
	reRoadLicence  = regexp.MustCompile(`\b(ehliyet(i|im|li)?|surucu belgesi|(driving|drivers?|driver s) licen[cs]es?)\b`)
	reOtherLicence = regexp.MustCompile(`\b(forklift|ekskavator|excavator|digger|kepce|loder|loader|dozer|greyder|grader|telehandler|vinc|crane|traktor|tractor|is makin[ea]|istif|transpalet|kaptan|pilot|operator|telsiz|silindir|platform|bobcat|atv\b|yat\b|medeni|fiil|motor (ehliyet|surucu)|makinist|machine|plant|iha\b|insansiz|drone|uav|motosiklet|motorsiklet|motorcycle|motorbike|moped|scooter|tekne|boat|gemi|ship|denizci|tren|train|provisional|learner|instructor|egitmen|ogretmen|kurs|expired|suspended|iptal)`)
	reClassCode    = regexp.MustCompile(`^(a[12m]?|m|b1?e?|c1?e?|d1?e?|f|g)$`)
)

// classCodes splits the class of a driving licence ("B, C", "B ve C"). Free text
// ("Full UK") stays whole.
func classCodes(class string) []string {
	var codes []string
	for _, w := range strings.FieldsFunc(class, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch f := textnorm.Fold(w); {
		case reClassFiller.MatchString(f):
		case !reClassCode.MatchString(f):
			return []string{class}
		default:
			codes = append(codes, w)
		}
	}
	return codes
}

// isRoadLicence reports a driving licence that is not for a motorcycle or tractor only.
func isRoadLicence(name string) bool {
	var codes []string
	folded := strings.Join(strings.FieldsFunc(textnorm.Fold(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
	for _, w := range strings.Fields(folded) {
		if reClassCode.MatchString(w) {
			codes = append(codes, w)
		}
	}
	return reRoadLicence.MatchString(folded) && !reOtherLicence.MatchString(folded) && !noCarClass(strings.Join(codes, " "))
}

// isDrivingName reports whether a licence name is a driving licence.
func isDrivingName(name string) bool {
	f := textnorm.Fold(name)
	for _, k := range []string{"ehliyet", "surucu", "driving", "driver"} {
		if strings.Contains(f, k) {
			return true
		}
	}
	return false
}

// ProfileGroups lists the user's own alias groups (skill name first, then its
// translations and aliases) for NewNormalizer.
func ProfileGroups(p *profile.Profile) [][]string {
	var out [][]string
	for _, g := range p.Skills {
		for _, s := range g.Items {
			if len(s.Aliases) > 0 || s.NameEN != "" || s.NameTR != "" {
				out = append(out, append([]string{s.Name, s.NameEN, s.NameTR}, s.Aliases...))
			} else if !strings.ContainsAny(s.Name, "/&,;") && !strings.Contains(s.Name, " ve ") && !strings.Contains(s.Name, " and ") {
				out = append(out, []string{s.Name}) // known: "C/C++" names two skills
			}
		}
	}
	return out
}
