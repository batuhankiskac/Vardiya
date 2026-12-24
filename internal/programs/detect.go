package programs

import (
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// Detection is the outcome of reading a program page.
type Detection struct {
	Status   string // StatusOpen, StatusClosed or StatusUnknown
	ApplyURL string // the application link when found
	Signal   string // why, for logs and the UI
}

// closedPhrases appear on pages whose applications are not running (folded
// text; Youthall shows "Başvurular henüz başlamadı.").
var closedPhrases = []string{
	"basvurular henuz baslamadi",
	"basvurular sona erdi",
	"basvurular kapandi",
	"basvuru donemi sona erdi",
	"basvurular su anda kapali",
	"applications are closed",
	"applications have closed",
}

// applyLabels are the exact (folded) link texts that mean "apply here". Exact
// matches only: a nav item "Başvuru süreci" must not count.
var applyLabels = map[string]bool{
	"hemen basvur": true, "basvur": true, "basvuru yap": true, "basvuruyu baslat": true,
	"hemen basvuru yap": true, "simdi basvur": true, "apply": true, "apply now": true,
}

// DetectOpen reads a program page and decides whether applications are open.
// Signals in order: JSON-LD validThrough (future = open, past = closed; one
// that names only a date is open through the end of that day on the user's
// own clock, the same rule match.checkDeadline applies to job deadlines), a
// closed phrase, an apply link or an InStock Offer. Unknown means "no signal",
// which never flips a stored status. pageURL resolves relative apply links.
func DetectOpen(doc, pageURL string, now time.Time) Detection {
	for _, b := range webfetch.LDBlocks(doc) {
		if v, ok := b["validThrough"].(string); ok && v != "" {
			if end := model.ParseTime(webfetch.Deadline(v)); !end.IsZero() {
				if model.IsDateOnly(end) {
					end = model.EndOfDay(end) // a date is valid through that whole day
				}
				if model.DeadlineIn(end, now.Location()).After(now) {
					return Detection{Status: StatusOpen, ApplyURL: ldURL(b), Signal: "validThrough"}
				}
				return Detection{Status: StatusClosed, Signal: "validThrough geçmiş"}
			}
		}
	}
	link, closedText := scanPage(doc, pageURL)
	if closedText { // before the link: a site header keeps its "Başvur" button
		return Detection{Status: StatusClosed, Signal: "başvuru kapalı ifadesi"}
	}
	if link != "" {
		return Detection{Status: StatusOpen, ApplyURL: link, Signal: "Başvur bağlantısı"}
	}
	for _, b := range webfetch.LDBlocks(doc) {
		if offers, ok := b["offers"].([]any); ok {
			for _, o := range offers {
				om, _ := o.(map[string]any)
				if av, _ := om["availability"].(string); strings.HasSuffix(av, "InStock") {
					u, _ := om["url"].(string)
					return Detection{Status: StatusOpen, ApplyURL: u, Signal: "JSON-LD Offer InStock"}
				}
			}
		}
	}
	return Detection{Status: StatusUnknown, Signal: "sinyal yok"}
}

func ldURL(b map[string]any) string {
	if s, ok := b["url"].(string); ok {
		return s
	}
	return ""
}

// scanPage walks the HTML once: the first apply link (absolute URL) and
// whether a closed phrase occurs in the visible text.
func scanPage(doc, pageURL string) (applyLink string, closed bool) {
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return "", false
	}
	var text strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "noscript") {
			return
		}
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
			text.WriteByte(' ')
		}
		if n.Type == html.ElementNode && n.Data == "a" && applyLink == "" {
			href := attr(n, "href")
			if applyLabels[textnorm.Key(nodeText(n))] && href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "javascript:") {
				applyLink = absURL(pageURL, href)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	folded := textnorm.Key(text.String())
	for _, ph := range closedPhrases {
		if strings.Contains(folded, ph) {
			return applyLink, true
		}
	}
	return applyLink, false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func absURL(base, href string) string {
	b, err := url.Parse(base)
	if err != nil {
		return href
	}
	h, err := url.Parse(href)
	if err != nil {
		return href
	}
	return b.ResolveReference(h).String()
}
