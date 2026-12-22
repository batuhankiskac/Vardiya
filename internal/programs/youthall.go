package programs

import (
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// Youthall talent-program pages carry a schema.org Course (name, provider,
// locations) and a hero strip of tags: places, class years, "Yeni Mezun" and
// the month the program usually takes applications ("Mart +1"). The page has
// no machine-readable application dates, so the month is only a hint and the
// resulting window is always estimated.

var heroTag = regexp.MustCompile(`(?s)c-tpd-hero__tag">(.*?)</li>`)
var htmlTag = regexp.MustCompile(`<[^>]+>`)
var classTag = regexp.MustCompile(`^(\d)\.\s*S[ıi]n[ıi]f$`)

var monthByName = map[string]int{
	"ocak": 1, "subat": 2, "mart": 3, "nisan": 4, "mayis": 5, "haziran": 6,
	"temmuz": 7, "agustos": 8, "eylul": 9, "ekim": 10, "kasim": 11, "aralik": 12,
}

// heroTags returns the cleaned text of the hero tag strip.
func heroTags(doc string) []string {
	var out []string
	for _, m := range heroTag.FindAllStringSubmatch(doc, -1) {
		t := strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(m[1], " "))), " ")
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ParseYouthall builds a Program from a Youthall talent-program page. ok is
// false when the page has no Course data.
func ParseYouthall(doc, pageURL string) (Program, bool) {
	c, found := webfetch.ParseCourse(doc)
	if !found || c.Name == "" {
		return Program{}, false
	}
	p := Program{
		Company: c.OrgName, Name: c.Name, URL: pageURL, Source: SourceYouthall,
		Key: "youthall-" + slugOf(pageURL),
	}
	if p.Company == "" {
		p.Company = i18n.L("programs.unknownCompany")
	}
	for _, tag := range heroTags(doc) {
		fold := textnorm.Key(strings.Fields(tag + " ")[0])
		if m := classTag.FindStringSubmatch(tag); m != nil {
			n, _ := strconv.Atoi(m[1])
			p.Classes = append(p.Classes, n)
			continue
		}
		if strings.HasPrefix(textnorm.Key(tag), "yeni mezun") {
			p.NewGradOK = true
			continue
		}
		if mo, ok := monthByName[fold]; ok {
			if p.StartMonth == 0 {
				p.StartMonth, p.EndMonth = mo, mo
			}
			continue
		}
		if p.Location == "" {
			p.Location = tag
		}
	}
	p.Type = inferType(c.Name + " " + c.Description)
	return p, true
}

// inferType guesses the program type from its name and description; the
// default is a term-time internship, which the user can correct.
func inferType(text string) Type {
	t := textnorm.Fold(text)
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(t, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("management trainee", "yonetici adayi", " mt "):
		return TypeMT
	case has("uzun donem", "long term", "long-term"):
		return TypeLong
	case has("yaz staj", "summer"):
		return TypeSummer
	case has("yeni mezun", "graduate programme", "graduate program", "new grad"):
		return TypeNewGrad
	}
	return TypeTerm
}

func slugOf(u string) string {
	u, _, _ = strings.Cut(u, "?")
	u, _, _ = strings.Cut(u, "#")
	u = strings.TrimRight(u, "/")
	if i := strings.LastIndex(u, "/"); i >= 0 {
		return u[i+1:]
	}
	return u
}
