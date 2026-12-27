package webfetch

import (
	"encoding/json"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/batuhankiskac/vardiya/internal/sources"
)

// JobPostingLD is the subset of schema.org/JobPosting Vardiya uses.
type JobPostingLD struct {
	Title        string
	Description  string // HTML, as published
	DatePosted   string
	ValidThrough string
	Employment   []string // schema.org employmentType values, upper-case
	OrgName      string
	OrgURL       string
	Locations    []PlaceLD
	Remote       bool // jobLocationType == TELECOMMUTE
	Identifier   string
	ApplyURL     string
	SalaryText   string
}

// PlaceLD is a postal address from jobLocation / CourseInstance.location.
type PlaceLD struct {
	City    string
	Region  string
	Country string
	Text    string // the whole place when it is not split up
}

// CourseLD is the subset of schema.org/Course used for Youthall talent
// programs, which publish a Course instead of a JobPosting.
type CourseLD struct {
	Name        string
	Description string
	URL         string
	OrgName     string
	OrgURL      string
	Language    string
	Locations   []PlaceLD
	Remote      bool
}

// LDBlocks returns the decoded JSON of every application/ld+json script,
// flattening arrays and @graph containers into single objects.
func LDBlocks(doc string) []map[string]any {
	var out []map[string]any
	n, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return nil
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" {
			for _, a := range n.Attr {
				if a.Key == "type" && strings.EqualFold(strings.TrimSpace(a.Val), "application/ld+json") && n.FirstChild != nil {
					var v any
					if json.Unmarshal([]byte(strings.Map(noControl, n.FirstChild.Data)), &v) == nil {
						out = append(out, flattenLD(v)...)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

// noControl: JSON allows no line break inside a string, many pages have one.
func noControl(r rune) rune {
	if r < ' ' {
		return ' '
	}
	return r
}

func flattenLD(v any) []map[string]any {
	switch x := v.(type) {
	case []any:
		var out []map[string]any
		for _, e := range x {
			out = append(out, flattenLD(e)...)
		}
		return out
	case map[string]any:
		out := []map[string]any{x}
		if g, ok := x["@graph"]; ok {
			out = append(out, flattenLD(g)...)
		}
		return out
	}
	return nil
}

func hasType(m map[string]any, want string) bool {
	switch t := m["@type"].(type) {
	case string:
		return t == want
	case []any:
		for _, e := range t {
			if s, _ := e.(string); s == want {
				return true
			}
		}
	}
	return false
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case map[string]any:
		for _, k := range []string{"name", "value", "@id", "url"} {
			if s := str(x[k]); s != "" {
				return s
			}
		}
	case []any:
		if len(x) > 0 {
			return str(x[0])
		}
	}
	return ""
}

// name is str for a value shown as it is: many sites escape it as if it were HTML.
func name(v any) string { return strings.TrimSpace(html.UnescapeString(str(v))) }

func strList(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{strings.ToUpper(strings.TrimSpace(x))}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, strings.ToUpper(strings.TrimSpace(s)))
			}
		}
		return out
	}
	return nil
}

func places(v any) []PlaceLD {
	var list []any
	switch x := v.(type) {
	case []any:
		list = x
	case map[string]any, string:
		list = []any{x}
	default:
		return nil
	}
	var out []PlaceLD
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			if s, _ := e.(string); name(s) != "" {
				out = append(out, PlaceLD{Text: name(s)})
			}
			continue
		}
		addr, _ := m["address"].(map[string]any)
		if addr == nil {
			addr = m
		}
		p := PlaceLD{City: name(addr["addressLocality"]), Region: name(addr["addressRegion"]), Country: name(addr["addressCountry"])}
		if s, _ := m["address"].(string); s != "" {
			p.Text = name(s)
		}
		if p != (PlaceLD{}) {
			out = append(out, p)
		}
	}
	return out
}

// ParseJobPostings returns every JobPosting found in the page's JSON-LD.
func ParseJobPostings(doc string) []JobPostingLD {
	var out []JobPostingLD
	for _, m := range LDBlocks(doc) {
		if !hasType(m, "JobPosting") {
			continue
		}
		jp := JobPostingLD{
			Title: name(m["title"]), Description: str(m["description"]),
			DatePosted: str(m["datePosted"]), ValidThrough: str(m["validThrough"]),
			Employment: strList(m["employmentType"]), Identifier: identifier(m["identifier"]),
			Locations: places(m["jobLocation"]), ApplyURL: str(m["url"]),
		}
		if org, ok := m["hiringOrganization"].(map[string]any); ok {
			jp.OrgName, jp.OrgURL = name(org["name"]), str(org["url"])
		} else {
			jp.OrgName = name(m["hiringOrganization"])
		}
		jp.Remote = strings.EqualFold(str(m["jobLocationType"]), "TELECOMMUTE")
		jp.SalaryText = salaryText(m)
		// Many sites escape the values as if they were HTML.
		if !strings.Contains(jp.Description, "<") && strings.Contains(jp.Description, "&lt;") {
			jp.Description = html.UnescapeString(jp.Description)
		}
		if jp.Title != "" {
			out = append(out, jp)
		}
	}
	return out
}

// salaryText writes baseSalary in the form salary.Parse reads ("TRY 45000-60000
// per month"); "" when no amount is stated.
func salaryText(m map[string]any) string {
	bs, ok := m["baseSalary"].(map[string]any)
	if !ok {
		bs = map[string]any{"currency": m["salaryCurrency"], "value": m["baseSalary"]}
	}
	val, ok := bs["value"].(map[string]any)
	if !ok {
		val = bs // the amounts stand next to the currency
	}
	amount := func(k string) string {
		s := str(val[k])
		if v, ok := val[k].(float64); ok {
			s = sources.PayAmount(v)
		}
		if !strings.ContainsAny(s, "123456789") {
			return "" // zero, or words ("Competitive")
		}
		return s
	}
	lo, hi := amount("minValue"), amount("maxValue")
	switch {
	case lo != "" && hi != "" && lo != hi:
		lo += "-" + hi
	case lo == "" && hi != "":
		lo = "max. " + hi
	case lo == "":
		lo = amount("value")
	}
	if lo == "" {
		return ""
	}
	unit := str(val["unitText"])
	if unit == "" {
		unit = str(bs["unitText"])
	}
	return strings.Join(strings.Fields(str(bs["currency"])+" "+lo+" "+sources.PayInterval(unit)), " ")
}

// ParseCourse returns the first Course in the page's JSON-LD, if any.
func ParseCourse(doc string) (CourseLD, bool) {
	for _, m := range LDBlocks(doc) {
		if !hasType(m, "Course") {
			continue
		}
		c := CourseLD{Name: name(m["name"]), Description: str(m["description"]), URL: str(m["url"]), Language: str(m["inLanguage"])}
		if prov, ok := m["provider"].(map[string]any); ok {
			c.OrgName, c.OrgURL = name(prov["name"]), str(prov["sameAs"])
		}
		if inst, ok := m["hasCourseInstance"].([]any); ok {
			for _, i := range inst {
				im, _ := i.(map[string]any)
				if im == nil {
					continue
				}
				c.Locations = append(c.Locations, places(im["location"])...)
				if strings.EqualFold(str(im["courseMode"]), "online") {
					c.Remote = true
				}
			}
		}
		if c.Name != "" {
			return c, true
		}
	}
	return CourseLD{}, false
}

// identifier reads schema.org identifier: a plain value or a PropertyValue
// whose "value" is the id ("name" is just the issuer, e.g. "Youthall").
func identifier(v any) string {
	if list, ok := v.([]any); ok {
		for _, e := range list {
			if id := identifier(e); id != "" {
				return id
			}
		}
		return ""
	}
	if m, ok := v.(map[string]any); ok {
		return str(m["value"])
	}
	return str(v)
}
