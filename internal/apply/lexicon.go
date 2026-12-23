package apply

import (
	"slices"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// The lexicon has two built-in packs:
//
//   - the "tech pack" (builtinTech, builtinAliases): software and hardware
//     names. Unambiguous names are always known (an invented "Kubernetes" in
//     a nurse's letter must still be caught); the ambiguous ones that are
//     also ordinary words ("Go", "Spring", "Express", "Unity") are only
//     detected when the profile is technical (see techPack), so a non-tech
//     CV does not get false flags for ordinary capitalised words;
//   - the general professional pack (builtinProfessional,
//     professionalAliases): office/ERP software, equipment and safety or
//     quality systems that appear in any profession's CV (Excel, SAP, Logo,
//     forklift, İSG/OHS, HACCP ...), with TR/EN synonym groups.
//
// On top of both, every term the profile itself names (skills, aliases,
// bullet and project tech, licence names) is known and grounded.

// builtinTech are technology names the validator recognises even when the
// profile does not mention them: an invented "Kubernetes" must be caught
// precisely because the profile lacks it. Matching is on folded text with
// word boundaries. Names in ambiguousTech are also ordinary words or single
// letters, so they only count when written with exactly this casing.
var builtinTech = []string{
	// languages
	"Go", "Golang", "Python", "Java", "JavaScript", "TypeScript", "C++", "C#", "C", "Rust", "Ruby", "PHP", "Kotlin", "Swift",
	"Dart", "Scala", "R", "MATLAB", "SQL", "PL/SQL", "Bash", "Lua", "Haskell", "Elixir", "Perl", "Assembly", "Verilog", "VHDL",
	"HTML", "CSS", "SASS", "GraphQL", "Solidity", "Objective-C", "Zig",
	// frameworks and libraries
	"React", "React Native", "Next.js", "Vue", "Vue.js", "Angular", "Svelte", "Node.js", "Express", "Django", "Flask", "FastAPI",
	"Spring", "Spring Boot", "Laravel", "Rails", "Ruby on Rails", ".NET", "ASP.NET", "Flutter", "Unity", "Unreal Engine", "Godot",
	"Tailwind", "Bootstrap", "jQuery", "Redux", "Electron", "Wails", "Qt", "OpenGL", "Vulkan", "Gin", "NestJS", "Hibernate",
	"JUnit", "Pytest", "Jest", "Cypress", "Selenium", "Playwright",
	// data and ML
	"TensorFlow", "PyTorch", "Keras", "scikit-learn", "Pandas", "NumPy", "Spark", "Hadoop", "Kafka", "Airflow", "dbt", "Tableau",
	"Power BI", "OpenCV", "LangChain", "Hugging Face", "XGBoost", "Jupyter", "Snowflake", "BigQuery",
	// databases
	"PostgreSQL", "Postgres", "MySQL", "MariaDB", "SQLite", "MongoDB", "Redis", "Elasticsearch", "Cassandra", "DynamoDB", "Oracle",
	"Firebase", "Supabase", "Neo4j",
	// cloud, devops, tools
	"AWS", "Azure", "GCP", "Google Cloud", "Docker", "Kubernetes", "Terraform", "Ansible", "Jenkins", "GitHub Actions", "GitLab CI",
	"CI/CD", "Linux", "Nginx", "Grafana", "Prometheus", "Git", "GitHub", "GitLab", "Jira", "Figma", "Postman", "RabbitMQ", "gRPC",
	"REST", "WebSocket", "OAuth", "JWT", "Helm", "OpenShift", "Datadog", "Sentry", "Vercel", "Heroku", "Cloudflare",
	// hardware
	"Arduino", "Raspberry Pi", "STM32", "FPGA", "ESP32", "ROS",
}

// builtinProfessional are tool, software, equipment and system names common
// in non-software CVs (office, accounting/ERP, retail, logistics, health and
// safety, quality, design). Like builtinTech they are detected so that an
// invented one is caught, and grounded when the profile names them.
var builtinProfessional = []string{
	// office and accounting / ERP software
	"Excel", "Microsoft Excel", "Word", "PowerPoint", "Microsoft Office", "MS Office", "Outlook", "Google Sheets", "Google Workspace",
	"SAP", "SAP FI", "SAP MM", "SAP SD", "ERP", "Logo", "Logo Tiger", "Netsis", "Mikro", "Paraşüt", "QuickBooks", "Oracle NetSuite",
	"Dynamics 365", "CRM", "Salesforce", "HubSpot", "Zoho", "e-Fatura", "e-Defter", "e-Arşiv", "UYAP", "SGK", "KEP",
	// retail, logistics, production
	"POS", "WMS", "Forklift", "RFID", "Lean", "Kaizen", "5S", "Six Sigma", "SPC", "CNC", "PLC", "SCADA",
	// health, safety, quality
	"İSG", "OHS", "HACCP", "ISO 9001", "ISO 14001", "ISO 45001", "ISO 27001", "GMP", "HBYS", "e-Nabız", "MEDULA", "BLS", "ACLS",
	// design and media
	"AutoCAD", "Revit", "SolidWorks", "SketchUp", "3ds Max", "Photoshop", "Illustrator", "InDesign", "Premiere Pro", "After Effects",
	"Canva", "Final Cut Pro", "DaVinci Resolve", "Lightroom", "CorelDRAW",
	// marketing and analytics
	"Google Ads", "Google Analytics", "Meta Ads", "SEO", "SEM", "SPSS", "Stata", "Minitab",
}

// professionalAliases are synonym groups of the professional pack, including
// TR/EN pairs, so a Turkish fact supports its English rewording and back.
var professionalAliases = [][]string{
	{"Excel", "Microsoft Excel", "MS Excel"},
	{"Word", "Microsoft Word", "MS Word"},
	{"Microsoft Office", "MS Office", "Office 365", "Microsoft 365"},
	{"Logo", "Logo Tiger", "Logo Go", "Logo Yazılım"},
	{"ERP", "Kurumsal Kaynak Planlama", "Enterprise Resource Planning"},
	{"CRM", "Müşteri İlişkileri Yönetimi", "Customer Relationship Management"},
	{"İSG", "OHS", "OHSAS", "İş Sağlığı ve Güvenliği", "Occupational Health and Safety", "Occupational Safety"},
	{"BLS", "Temel Yaşam Desteği", "Basic Life Support"},
	{"ACLS", "İleri Yaşam Desteği", "Advanced Cardiac Life Support"},
	{"Forklift", "Forklift operatörlüğü", "Forklift operation"},
	{"Barkod okuyucu", "Barcode scanner"},
	{"POS", "Yazar kasa", "Cash register", "POS terminal"},
	{"WMS", "Depo Yönetim Sistemi", "Warehouse Management System"},
	{"HBYS", "Hastane Bilgi Yönetim Sistemi", "Hospital Information System"},
	{"e-Fatura", "e-Invoice", "E-invoicing"},
	{"Six Sigma", "Altı Sigma"},
	{"Lean", "Yalın Üretim", "Lean Manufacturing"},
	{"Google Ads", "Google AdWords"},
	{"Meta Ads", "Facebook Ads"},
}

// professionalSynonyms are TR/EN groups of ordinary professional phrases
// ("hasta bakımı" = "patient care"). They are "quiet": known for synonym
// matching (keyword gaps, grounding a translation) but not detected as
// claims by themselves, because they are everyday words that would flag
// harmless sentences. A phrase the profile itself names is detected.
var professionalSynonyms = [][]string{
	{"Hasta bakımı", "Patient care"},
	{"Ön muhasebe", "Pre-accounting", "Bookkeeping"},
	{"Genel muhasebe", "General accounting"},
	{"Bordro", "Payroll"},
	{"Stok yönetimi", "Inventory management", "Stock management"},
	{"Müşteri hizmetleri", "Customer service"},
	{"Müşteri ilişkileri", "Customer relations"},
	{"Satış", "Sales"},
	{"İlk yardım", "First aid"},
	{"Barkod", "Barcode"},
	{"Transpalet", "Pallet jack"},
	{"Sınıf yönetimi", "Classroom management"},
	{"Ders planı", "Lesson planning", "Lesson plan"},
	{"Sürücü belgesi", "Ehliyet", "Driving licence", "Driver's license", "Driving license"},
}

// ambiguousTech (folded) need an upper-case first letter to count.
var ambiguousTech = map[string]bool{"go": true, "c": true, "r": true, "rust": true, "ruby": true, "swift": true, "dart": true, "spark": true,
	"express": true, "spring": true, "unity": true, "oracle": true, "zig": true, "gin": true, "helm": true, "sentry": true, "assembly": true, "node": true, "elastic": true,
	// professional pack: also ordinary words
	"word": true, "logo": true, "mikro": true, "lean": true, "outlook": true, "canva": true}

// everydayTech (folded) are ordinary words when a text writes them in lower
// case ("the rest of the team"); a source may still name the tool that way.
var everydayTech = map[string]bool{"rest": true, "react": true, "excel": true, "flask": true, "jest": true, "rails": true, "bootstrap": true,
	"electron": true, "illustrator": true}

// techOnlyAmbiguous are the ambiguous tech-pack names that are skipped when
// the profile is not technical (their professional-pack homonyms such as
// "Word" or "Logo" stay).
func techOnlyAmbiguous(folded string) bool {
	switch folded {
	case "word", "logo", "mikro", "lean", "outlook", "canva":
		return false
	}
	return ambiguousTech[folded]
}

// techPack reports whether the tech pack's ambiguous names apply: the
// profile has a technical role category, or states no category at all
// (older profiles were all software profiles).
func techPack(p *profile.Profile) bool {
	if p == nil || len(p.Preferences.RoleCategories) == 0 {
		return true
	}
	for _, c := range p.Preferences.RoleCategories {
		if slices.Contains(roles.Technical, c) {
			return true
		}
	}
	return false
}

// builtinAliases are groups of names for the same thing; a group member in
// the source supports any other member in the output.
var builtinAliases = [][]string{
	{"Go", "Golang"},
	{"JavaScript", "JS"},
	{"TypeScript", "TS"},
	{"PostgreSQL", "Postgres", "PSQL"},
	{"Kubernetes", "K8s"},
	{"Node.js", "NodeJS", "Node"},
	{"C++", "CPP"},
	{"React", "ReactJS", "React.js"},
	{"Vue", "Vue.js", "VueJS"},
	{"Next.js", "NextJS"},
	{"MongoDB", "Mongo"},
	{"Google Cloud", "GCP"},
	{"AWS", "Amazon Web Services"},
	{".NET", "dotnet", "ASP.NET"},
	{"scikit-learn", "sklearn"},
	{"Elasticsearch", "Elastic"},
	{"HTML", "HTML5"},
	{"CSS", "CSS3"},
	{"CI/CD", "CICD"},
	{"Machine Learning", "ML", "Makine Öğrenmesi", "Makine Öğrenimi"},
	{"Artificial Intelligence", "AI", "Yapay Zeka"},
}

// Lexicon knows which technology names exist and which are synonyms. It is
// built from the master profile (skill names, aliases, bullet and project
// tech) on top of the built-in list.
type Lexicon struct {
	terms []string          // folded, longest first, detection candidates
	canon map[string]string // folded term -> display form
	group map[string]int    // folded term -> alias group
	quiet map[string]bool   // folded terms known for synonyms only, never detected
	n     int
}

// NewLexicon builds the lexicon; p may be nil.
func NewLexicon(p *profile.Profile) *Lexicon {
	lx := &Lexicon{canon: map[string]string{}, group: map[string]int{}, quiet: map[string]bool{}}
	tech := techPack(p)
	keep := func(names []string) []string {
		if tech {
			return names
		}
		var out []string
		for _, n := range names {
			if !techOnlyAmbiguous(textnorm.Fold(n)) {
				out = append(out, n)
			}
		}
		return out
	}
	for _, t := range keep(builtinTech) {
		lx.add(t)
	}
	for _, g := range builtinAliases {
		lx.alias(keep(g))
	}
	for _, t := range builtinProfessional {
		lx.add(t)
	}
	for _, g := range professionalAliases {
		lx.alias(g)
	}
	for _, g := range professionalSynonyms {
		for _, n := range g {
			if f := textnorm.Fold(n); f != "" {
				if _, known := lx.canon[f]; !known {
					lx.quiet[f] = true
				}
			}
		}
		lx.alias(g)
	}
	if p != nil {
		// Terms the profile names are claims worth detecting, even quiet ones.
		for _, t := range profileTerms(p) {
			delete(lx.quiet, textnorm.Fold(strings.TrimSpace(t)))
		}
		for _, g := range p.Skills {
			for _, s := range g.Items {
				lx.alias(append([]string{s.Name, s.NameEN, s.NameTR}, s.Aliases...))
			}
		}
		for _, l := range p.Licences {
			lx.alias([]string{l.Name, l.NameEN, l.NameTR})
		}
		for _, t := range profile.SkillTerms(p) {
			lx.add(t)
		}
	}
	lx.terms = lx.terms[:0]
	for t := range lx.canon {
		lx.terms = append(lx.terms, t)
	}
	sort.Slice(lx.terms, func(i, j int) bool {
		if len(lx.terms[i]) != len(lx.terms[j]) {
			return len(lx.terms[i]) > len(lx.terms[j])
		}
		return lx.terms[i] < lx.terms[j]
	})
	return lx
}

func (lx *Lexicon) add(name string) {
	name = strings.TrimSpace(name)
	f := textnorm.Fold(name)
	if f == "" {
		return
	}
	if _, ok := lx.canon[f]; !ok {
		lx.canon[f] = name
	}
}

// alias registers names as synonyms (merging groups they already belong to).
func (lx *Lexicon) alias(names []string) {
	var folded []string
	for _, n := range names {
		if f := textnorm.Fold(strings.TrimSpace(n)); f != "" {
			folded = append(folded, f)
			lx.add(n)
		}
	}
	if len(folded) == 0 {
		return
	}
	target := -1
	for _, f := range folded {
		if g, ok := lx.group[f]; ok {
			target = g
			break
		}
	}
	if target < 0 {
		lx.n++
		target = lx.n
	}
	merge := map[int]bool{}
	for _, f := range folded {
		if g, ok := lx.group[f]; ok && g != target {
			merge[g] = true
		}
		lx.group[f] = target
	}
	if len(merge) > 0 {
		for k, g := range lx.group {
			if merge[g] {
				lx.group[k] = target
			}
		}
	}
}

// groupOf identifies a term's synonym group; terms without one are their own.
func (lx *Lexicon) groupOf(folded string) string {
	if g, ok := lx.group[folded]; ok {
		return "g" + itoa(g)
	}
	return "t:" + folded
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Aliases lists the display names of every synonym of name (including itself).
func (lx *Lexicon) Aliases(name string) []string {
	f := textnorm.Fold(strings.TrimSpace(name))
	g, ok := lx.group[f]
	if !ok {
		return []string{name}
	}
	var out []string
	for t, gg := range lx.group {
		if gg == g {
			out = append(out, lx.canon[t])
		}
	}
	sort.Strings(out)
	return out
}

// profileTerms are every term the profile names: skills with variants and
// aliases, licence names, bullet and project tech.
func profileTerms(p *profile.Profile) []string {
	var out []string
	for _, g := range p.Skills {
		for _, s := range g.Items {
			out = append(out, s.Name, s.NameEN, s.NameTR)
			out = append(out, s.Aliases...)
		}
	}
	for _, l := range p.Licences {
		out = append(out, l.Name, l.NameEN, l.NameTR)
	}
	return append(out, profile.SkillTerms(p)...)
}

// IsBuiltinTech reports whether name is a well-known technology or product name
// from the built-in lists (it reads the same in every language).
func IsBuiltinTech(name string) bool {
	f := textnorm.Fold(strings.TrimSpace(name))
	switch f {
	case "isg", "ohs", "e-fatura", "e-defter", "e-arsiv": // these have a translation
		return false
	}
	same := func(t string) bool { return textnorm.Fold(t) == f }
	return slices.ContainsFunc(builtinTech, same) || slices.ContainsFunc(builtinProfessional, same)
}
