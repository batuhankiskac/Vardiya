package match

import (
	"math"
	"regexp"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

var (
	// Programming-language and framework names whose punctuation carries meaning.
	symbolReplacer = strings.NewReplacer("c++", "cpp", "c#", "csharp", "f#", "fsharp",
		"asp.net", "asp dotnet", "vb.net", "vb dotnet", "ado.net", "ado dotnet", ".net", "dotnet", "node.js", "nodejs",
		"next.js", "nextjs", "vue.js", "vuejs", "react.js", "reactjs", "ci/cd", "cicd")
	dotInWord = regexp.MustCompile(`(\p{L})\.(\p{L})`)
)

// stopwords: Turkish and English function words and posting boilerplate.
var stopwords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`ve ile bir bu su icin gibi olan olarak da de en daha veya ya ki mi mu uzere sahip biz siz
		ise ancak hem her tum ayni cok az ne nasil nitelikli aranan aday adaylar tercihen
		the and or of to in for a an with on at is are be we you our your as by will from this that have has can not
		all any about into than their they us who what which also more must should work working team role job position
		experience years year ability strong good knowledge skills`) {
		m[w] = true
	}
	return m
}()

// possessives are the endings of the second noun of a Turkish compound.
var possessives = []string{"leri", "lari", "si", "su", "i", "u"}

// synonyms folds Turkish posting vocabulary onto the English terms skills
// are usually written in, so a Turkish posting matches an English profile.
var synonyms = map[string]string{
	"yazilim": "software", "gelistirici": "developer", "gelistirme": "development", "muhendis": "engineer",
	"muhendisligi": "engineering", "stajyer": "intern", "staj": "internship", "veri": "data", "yapay": "artificial",
	"zeka": "intelligence", "makine": "machine", "ogrenmesi": "learning", "guvenlik": "security", "arayuz": "interface",
	"uygulama": "application", "uygulamalari": "application", "sunucu": "server", "veritabani": "database",
	"bulut": "cloud", "mobil": "mobile", "tasarim": "design", "analist": "analyst", "tasarimci": "designer", "guvenligi": "security", "analiz": "analysis",
	"otomasyon": "automation", "donanim": "hardware", "gomulu": "embedded", "dil": "language", "programlama": "programming",
	"bilgisayar": "computer", "mimari": "architecture", "surec": "process", "proje": "project", "test": "testing",
}

// stem is a prefix stemmer: keeping the first 5 runes folds the inflections
// of both Turkish (agglutinative suffixes) and English (-er, -ing, -s) at
// the price of a few collisions, which a keyword prefilter can afford.
func stem(w string) string {
	r := []rune(w)
	if len(r) > 5 {
		return string(r[:5])
	}
	return w
}

// Tokens splits text into normalised, stemmed, stop-word-free terms.
func Tokens(s string) []string {
	s = strings.ToLower(s)
	s = symbolReplacer.Replace(s)
	s = dotInWord.ReplaceAllString(s, "$1$2") // "node.js" style leftovers
	var out []string
	for _, w := range strings.Fields(textnorm.Key(s)) {
		if stopwords[w] {
			continue
		}
		if len(w) == 1 && w != "c" && w != "r" {
			continue
		}
		if syn, ok := synonyms[w]; ok {
			w = syn
		} else {
			for _, end := range possessives { // "mühendisi", "verileri"
				if syn, ok := synonyms[strings.TrimSuffix(w, end)]; ok {
					w = syn
					break
				}
			}
		}
		out = append(out, stem(w))
	}
	return out
}

// BM25 scores documents against a weighted query. IDF uses the "+1" form
// so it stays positive even on tiny corpora (one job, a handful of jobs).
type BM25 struct {
	docs   []map[string]int
	lens   []int
	avgLen float64
	df     map[string]int
	k1, b  float64
}

// NewBM25 indexes tokenised documents.
func NewBM25(docs [][]string) *BM25 {
	b := &BM25{k1: 1.2, b: 0.75, df: map[string]int{}}
	total := 0
	for _, d := range docs {
		tf := map[string]int{}
		for _, t := range d {
			tf[t]++
		}
		for t := range tf {
			b.df[t]++
		}
		b.docs = append(b.docs, tf)
		b.lens = append(b.lens, len(d))
		total += len(d)
	}
	if len(docs) > 0 {
		b.avgLen = float64(total) / float64(len(docs))
	}
	return b
}

func (b *BM25) idf(t string) float64 {
	n := float64(len(b.docs))
	df := float64(b.df[t])
	return math.Log(1 + (n-df+0.5)/(df+0.5))
}

// Score is the BM25 score of document i for the weighted query terms.
func (b *BM25) Score(query map[string]float64, i int) float64 {
	if i < 0 || i >= len(b.docs) || b.avgLen == 0 {
		return 0
	}
	var s float64
	for t, w := range query {
		f := float64(b.docs[i][t])
		if f == 0 {
			continue
		}
		norm := f * (b.k1 + 1) / (f + b.k1*(1-b.b+b.b*float64(b.lens[i])/b.avgLen))
		s += w * b.idf(t) * norm
	}
	return s
}

// Upper is the score a document would reach if it contained every query
// term that occurs anywhere in the corpus with saturated term frequency;
// Score/Upper is a 0-1 coverage-like number.
func (b *BM25) Upper(query map[string]float64) float64 {
	var s float64
	for t, w := range query {
		if b.df[t] > 0 {
			s += w * b.idf(t) * (b.k1 + 1)
		}
	}
	return s
}

// targetField is the term of a posting in the field of a target role; Tokens
// never returns it.
const targetField = "#field"

// TargetFields returns the role categories of the profile's target roles.
func TargetFields(p *profile.Profile) map[string]bool {
	out := map[string]bool{}
	for _, t := range p.Preferences.TargetRoles {
		if c := roles.FromTitle(t, ""); c != roles.Other {
			out[c] = true
		}
	}
	return out
}

// QueryTerms builds the weighted query from the profile: skill names and
// target roles count triple, the rest of the profile text once. Weights are
// capped so one repeated word cannot dominate.
func QueryTerms(skillTerms []string, roleText, bodyText string) map[string]float64 {
	q := map[string]float64{}
	add := func(text string, w float64) {
		for _, t := range Tokens(text) {
			q[t] = math.Min(q[t]+w, 4)
		}
	}
	for _, s := range skillTerms {
		add(s, 2)
	}
	add(roleText, 2)
	add(bodyText, 0.5)
	return q
}
