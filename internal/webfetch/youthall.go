package webfetch

import (
	"html"
	"regexp"
	"strings"
)

var heroTag = regexp.MustCompile(`(?s)c-tpd-hero__tag">(.*?)</li>`)
var htmlTag = regexp.MustCompile(`<[^>]+>`)

// YouthallTags returns the tags above the text of a Youthall programme page: its
// places, the classes it takes and the month of the application.
func YouthallTags(doc string) []string {
	var out []string
	for _, m := range heroTag.FindAllStringSubmatch(doc, -1) {
		t := strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(m[1], " "))), " ")
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}
