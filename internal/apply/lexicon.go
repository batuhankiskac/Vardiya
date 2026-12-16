package apply

import (
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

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

// ambiguousTech (folded) need an upper-case first letter to count.
var ambiguousTech = map[string]bool{"go": true, "c": true, "r": true, "rust": true, "ruby": true, "swift": true, "dart": true, "spark": true,
	"express": true, "spring": true, "unity": true, "oracle": true, "zig": true, "gin": true, "helm": true, "sentry": true, "assembly": true, "node": true, "elastic": true}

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
	n     int
}

// NewLexicon builds the lexicon; p may be nil.
func NewLexicon(p *profile.Profile) *Lexicon {
	lx := &Lexicon{canon: map[string]string{}, group: map[string]int{}}
	for _, t := range builtinTech {
		lx.add(t)
	}
	for _, g := range builtinAliases {
		lx.alias(g)
	}
	if p != nil {
		for _, g := range p.Skills {
			for _, s := range g.Items {
				lx.alias(append([]string{s.Name, s.NameEN, s.NameTR}, s.Aliases...))
			}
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

// IsBuiltinTech reports whether name is a well-known technology name from the
// built-in list (it reads the same in every language).
func IsBuiltinTech(name string) bool {
	f := textnorm.Fold(strings.TrimSpace(name))
	for _, t := range builtinTech {
		if textnorm.Fold(t) == f {
			return true
		}
	}
	return false
}
