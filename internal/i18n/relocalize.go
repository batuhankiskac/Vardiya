package i18n

import (
	"regexp"
	"strings"
	"sync"
)

// stored is a message as it stands in a stored text.
type stored struct {
	key   string
	re    *regexp.Regexp
	fixed int // letters of the message itself
}

var (
	verbRe = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)
	// Each table is built once; several goroutines read jobs at the same time.
	storedIn = map[string]func() []stored{
		TR: sync.OnceValue(func() []stored { return storedMessages(TR) }),
		EN: sync.OnceValue(func() []stored { return storedMessages(EN) }),
	}
)

// argNames are the messages used as arguments of others: "çalışma türü staj, ...".
var argNames = []string{"match.employment.", "match.seniority.", "match.role."}

func storedMessages(lang string) (out []stored) {
	for key, msg := range messages[lang] {
		var b strings.Builder
		at, fixed := 0, 0
		for _, v := range verbRe.FindAllStringIndex(msg, -1) {
			b.WriteString(regexp.QuoteMeta(msg[at:v[0]]))
			fixed += v[0] - at
			switch msg[v[1]-1] {
			case '%':
				b.WriteString("%")
			case 'd':
				b.WriteString(`(-?\d+)`)
			case 'f':
				b.WriteString(`(-?[\d.]+)`)
			default:
				b.WriteString(`(.*)`)
			}
			at = v[1]
		}
		b.WriteString(regexp.QuoteMeta(msg[at:]))
		out = append(out, stored{key, regexp.MustCompile(`(?s)^` + b.String() + `$`), fixed + len(msg) - at})
	}
	return out
}

// Relocalize gives a text the app stored in the language of the day in the current one.
// prefixes name the messages it can be; any other text comes back as it is.
func Relocalize(text string, prefixes ...string) string {
	if text == "" {
		return text
	}
	find := func(lang string) (best stored, args []string) {
		for _, s := range storedIn[lang]() {
			for _, p := range prefixes {
				if !strings.HasPrefix(s.key, p) || s.fixed <= best.fixed {
					continue
				}
				if m := s.re.FindStringSubmatch(text); m != nil {
					best, args = s, m[1:]
				}
			}
		}
		return best, args
	}
	cur := Current()
	if s, _ := find(cur); s.key != "" {
		return text
	}
	for _, lang := range []string{TR, EN} {
		if lang == cur {
			continue
		}
		s, args := find(lang)
		if s.key == "" {
			continue
		}
		n := 0
		return verbRe.ReplaceAllStringFunc(lookup(cur, s.key), func(v string) string {
			if v == "%%" {
				return "%"
			}
			if n++; n > len(args) {
				return ""
			}
			return Relocalize(args[n-1], argNames...)
		})
	}
	return text
}
