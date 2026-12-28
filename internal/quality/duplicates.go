package quality

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// maxBucket bounds the pairwise comparison inside one company bucket.
const maxBucket = 400

var companyNoise = map[string]bool{
	"as": true, "a": true, "s": true, "ltd": true, "sti": true, "inc": true, "llc": true, "gmbh": true,
	"corp": true, "co": true, "anonim": true, "sirketi": true, "limited": true, "ag": true, "plc": true,
}

func companyTokens(name string) []string {
	var out []string
	for i, w := range strings.Fields(textnorm.Key(name)) {
		if !companyNoise[w] && (i == 0 || w != "and" && w != "ve" && w != "und") { // "&" is no word of the key; "AND Digital" is a name
			out = append(out, w)
		}
	}
	return out
}

// reSAS: "Acme S.A.S.", not the S of "M&S A.Ş.".
var reSAS = regexp.MustCompile(`(?i)\ss\.\s?a\.\s?s\.?\s*$`)

// CompanyName is the folded name without the legal form at its end: "Acme A.Ş."
// and "Acme" are one employer.
func CompanyName(name string) string {
	w := strings.Fields(textnorm.Key(name))
	for len(w) > 1 && companyNoise[w[len(w)-1]] {
		// Letters can be the name: "M&S" and "M&Co" are two employers, "Plan A" is not "Plan".
		cut := 1
		if last := w[len(w)-1]; last == "a" || last == "s" { // "A.Ş.", "S.A."
			if cut = 2; len(w) > 3 && reSAS.MatchString(name) {
				cut = 3
			} else if len(w) == 2 || len(w[len(w)-2]) != 1 || w[len(w)-2] == last || !companyNoise[w[len(w)-2]] {
				break
			}
		}
		if len(w) == 2 && len(w[0]) == 1 && w[1] == "co" {
			break
		}
		w = w[:len(w)-cut]
	}
	return strings.Join(w, " ")
}

// sameCompany: the same words, or one name is the start of the other ("Acme" vs
// "Acme Teknoloji"). A word in between makes another employer: "İstanbul
// Üniversitesi" and "İstanbul Teknik Üniversitesi".
func sameCompany(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 || a[0] != b[0] {
		return false
	}
	small, big := a, b
	if len(small) > len(big) {
		small, big = big, small
	}
	if slices.Equal(small, big[:len(small)]) {
		return true
	}
	x, y := slices.Clone(small), slices.Clone(big)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

func tokenSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(textnorm.SignedKey(s)) {
		m[w] = true
	}
	return m
}

func jaccard[K comparable](a, b map[K]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// shingles are word 3-grams of the folded description.
func shingles(s string) map[string]bool {
	w := strings.Fields(textnorm.Key(s))
	m := map[string]bool{}
	for i := 0; i+3 <= len(w); i++ {
		m[w[i]+" "+w[i+1]+" "+w[i+2]] = true
	}
	return m
}

const (
	titleStrict = 0.8 // titles alone decide
	titleLoose  = 0.5 // titles plus matching descriptions decide
	descSimilar = 0.5
	minDescLen  = 200 // shorter descriptions (e-mail snippets) are not compared
)

type prepared struct {
	job     Job
	title   map[string]bool
	noCity  map[string]bool // the title without the city of the job
	company []string
	desc    map[string]bool // see shingles
	hasDesc bool
}

// shingles are built when a pair first needs them: keeping them for every
// posting takes a gigabyte on a large store.
func (p *prepared) shingles() map[string]bool {
	if !p.hasDesc {
		p.hasDesc = true
		if len(p.job.Description) >= minDescLen {
			p.desc = shingles(p.job.Description)
		}
	}
	return p.desc
}

// FindDuplicates groups likely duplicates across sources: same company and
// either a nearly identical title or a similar title with a similar
// description (see sameWork). Jobs of the same source and board company are
// never merged (one board listing the same title twice is two requisitions). It returns
// job id -> group id, where the group id is the lowest id in the group;
// only groups with at least two jobs appear.
func FindDuplicates(jobs []Job) map[int64]int64 {
	buckets := map[string][]*prepared{}
	for _, j := range jobs {
		toks := companyTokens(j.Company)
		if len(toks) == 0 {
			continue
		}
		p := &prepared{job: j, title: titleTokens(j.Title), noCity: tokenSet(withoutCity(j)), company: toks}
		buckets[toks[0]] = append(buckets[toks[0]], p)
	}
	parent := map[int64]int64{}
	members := map[int64][]*prepared{} // by group
	var find func(int64) int64
	find = func(x int64) int64 {
		if p, ok := parent[x]; ok && p != x {
			r := find(p)
			parent[x] = r
			return r
		}
		return x
	}
	group := func(p *prepared, id int64) []*prepared {
		if m := members[id]; m != nil {
			return m
		}
		return []*prepared{p}
	}
	union := func(a, b *prepared) {
		ra, rb := find(a.job.ID), find(b.job.ID)
		if ra == rb {
			return
		}
		// A copy without a city must not join the openings of two cities.
		ga, gb := group(a, ra), group(b, rb)
		for _, x := range ga {
			if slices.ContainsFunc(gb, func(y *prepared) bool { return apart(x, y) }) {
				return
			}
		}
		all := slices.Concat(ga, gb)
		if ra > rb {
			ra, rb = rb, ra
		}
		parent[rb], members[ra] = ra, all
		delete(members, rb)
		if _, ok := parent[ra]; !ok {
			parent[ra] = ra
		}
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b := buckets[k]
		if len(b) < 2 || len(b) > maxBucket {
			continue
		}
		for i := 0; i < len(b); i++ {
			for j := i + 1; j < len(b); j++ {
				if likelyDuplicate(b[i], b[j]) {
					union(b[i], b[j])
				}
			}
		}
	}
	out := map[int64]int64{}
	for id := range parent {
		out[id] = find(id)
	}
	return out
}

// apart: two openings of one source, or in two known cities.
func apart(a, b *prepared) bool {
	return a.job.Source == b.job.Source ||
		a.job.City != "" && b.job.City != "" && textnorm.Key(a.job.City) != textnorm.Key(b.job.City)
}

func likelyDuplicate(a, b *prepared) bool {
	if apart(a, b) || !sameCompany(a.company, b.company) {
		return false
	}
	ts := jaccard(a.title, b.title)
	if ts == 1 || len(a.noCity) > 0 && maps.Equal(a.noCity, b.noCity) {
		return true
	}
	if ts < titleLoose || !sameWork(a, b) {
		return false
	}
	return ts >= titleStrict || jaccard(a.shingles(), b.shingles()) >= descSimilar
}

var (
	// reGender: "(m/w/d)", "(f/m/x)" say nothing about the job.
	reGender = regexp.MustCompile(`(?i)\(\s*\p{L}(\s*[/|]\s*\p{L}){1,3}\s*\)`)
	// reTitlePart separates a remark in a title: "Nurse (Remote)", "Nurse - Ankara".
	reTitlePart = regexp.MustCompile(`[()\[\]|,:;/]|\s[-–—]|[-–—]\s`)
)

func titleTokens(title string) map[string]bool {
	return tokenSet(reGender.ReplaceAllString(title, " "))
}

// withoutCity is the title without the city of the job: "Verkäufer (m/w/d) in
// Berlin" is "Verkäufer".
func withoutCity(j Job) string {
	t := " " + textnorm.Fold(reGender.ReplaceAllString(j.Title, " ")) + " "
	if city := textnorm.Key(j.City); city != "" {
		t = strings.ReplaceAll(strings.ReplaceAll(t, " in "+city+" ", " "), " "+city+" ", " ")
	}
	return t
}

// sameWork: one title is the other with a remark set apart.
// Words within a title make another job, even below one text for all openings:
// "Senior Engineer" and "Engineer", or "Cashier - Kadıköy" and "Cashier - Şişli".
func sameWork(a, b *prepared) bool {
	short, long := a, b
	if len(short.title) > len(long.title) {
		short, long = long, short
	}
	parts := reTitlePart.Split(reGender.ReplaceAllString(long.job.Title, " "), -1)
	for i := range parts { // without parts i to k
		for k := i + 1; k <= len(parts); k++ {
			if maps.Equal(tokenSet(strings.Join(parts[:i], " ")+" "+strings.Join(parts[k:], " ")), short.title) {
				return true
			}
		}
	}
	return false
}

// DuplicateDetail is the UI explanation of a duplicate flag.
func DuplicateDetail(others int) string {
	return i18n.LN("quality.dup", others)
}
