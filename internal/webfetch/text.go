package webfetch

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// MaxTextChars caps readable text (a posting is never this long; a runaway
// page must not blow up an LLM prompt).
const MaxTextChars = 40000

var skipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "svg": true, "nav": true, "footer": true,
	"header": true, "form": true, "iframe": true, "template": true, "button": true, "select": true,
}

var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "li": true, "ul": true, "ol": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "tr": true, "table": true, "section": true, "article": true,
	"blockquote": true, "pre": true, "dt": true, "dd": true, "main": true,
}

// PageMeta is what a page says about itself outside the body text.
type PageMeta struct {
	Title    string // <title>, falling back to og:title
	H1       string
	SiteName string // og:site_name
}

// minText: a shorter <article> without the heading of the page is a teaser.
const minText = 80

// ReadableText returns the page's main text (the <main> or <article> element
// when it has text, else the body) with navigation, scripts and forms removed,
// block elements separated by newlines.
func ReadableText(doc string) (PageMeta, string) {
	var meta PageMeta
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return meta, ""
	}
	var body, main, article *html.Node
	unseen := "" // the first heading that is not shown
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if meta.Title == "" && n.FirstChild != nil {
					meta.Title = textnorm.Collapse(n.FirstChild.Data)
				}
			case "meta":
				var prop, content string
				for _, a := range n.Attr {
					switch a.Key {
					case "property", "name":
						prop = strings.ToLower(a.Val)
					case "content":
						content = a.Val
					}
				}
				switch prop {
				case "og:site_name":
					meta.SiteName = textnorm.Collapse(content)
				case "og:title":
					if meta.Title == "" {
						meta.Title = textnorm.Collapse(content)
					}
				}
			case "h1":
				if hidden(n) {
					break
				}
				if !notShown(n) {
					if meta.H1 == "" {
						meta.H1 = textnorm.Collapse(nodeText(n))
					}
				} else if unseen == "" { // of a page that shows itself by script
					unseen = textnorm.Collapse(nodeText(n))
				}
			case "body":
				if body == nil {
					body = n
				}
			case "main":
				if main == nil && !hidden(n) {
					main = n
				}
			case "article":
				if article == nil && !hidden(n) {
					article = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if meta.H1 == "" {
		meta.H1 = unseen
	}
	if main != nil {
		if t := readable(main); t != "" { // short is fine: "This job is closed"
			return meta, t
		}
	}
	if article != nil {
		if t := readable(article); len(t) >= minText || t != "" && hasNode(article, func(n *html.Node) bool { return n.Data == "h1" }) {
			return meta, t
		}
	}
	if body == nil {
		return meta, ""
	}
	return meta, readable(body)
}

// hidden: a single-page app may keep the view shown before under this
// attribute. Parts inside the text are read anyway: a closed tab may hold the
// requirements.
func hidden(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if (n.Data == "main" || n.Data == "article" || n.Data == "h1") && slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "hidden" }) {
			return true
		}
	}
	return false
}

var displayNone = regexp.MustCompile(`(?i)(^|;)\s*display\s*:\s*none`)

// notShown reports a heading inside something that is not shown, such as a closed login
// dialog. An open dialog may set aria-hidden on the page behind it, so that counts only
// on the dialog itself.
func notShown(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		dialog, off, open := n.Data == "dialog", false, false
		for _, a := range n.Attr {
			switch a.Key {
			case "hidden":
				return true
			case "style":
				if displayNone.MatchString(a.Val) {
					return true
				}
			case "role":
				dialog = dialog || a.Val == "dialog" || a.Val == "alertdialog"
			case "aria-hidden":
				off = a.Val == "true"
			case "open":
				open = true
			}
		}
		if dialog && (off || n.Data == "dialog" && !open) {
			return true
		}
	}
	return false
}

func readable(start *html.Node) string {
	var sb strings.Builder
	edge, own := 0, false // own: there is text outside headers and footers
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && skipTags[n.Data] && !(n.Data == "form" && pageForm(n)) && !ofPosting(n) {
			return
		}
		if n.Type == html.ElementNode && (n.Data == "header" || n.Data == "footer") {
			edge++
			defer func() { edge-- }()
		}
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
			own = own || edge == 0 && strings.TrimSpace(n.Data) != ""
		}
		isBlock := n.Type == html.ElementNode && blockTags[n.Data]
		if isBlock {
			sb.WriteByte('\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if isBlock {
			sb.WriteByte('\n')
		}
	}
	walk(start)
	if !own {
		return ""
	}
	return tidy(sb.String())
}

// ofPosting: a header or footer inside the main part belongs to the posting
// (employer, place, deadline), not to the site. A <main> may hold the whole
// site, though: there only an <article>, the heading or missing links tell.
func ofPosting(n *html.Node) bool {
	if n.Data != "header" && n.Data != "footer" {
		return false
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Data == "article" {
			return true
		}
		if p.Data == "main" {
			is := func(tag string) func(*html.Node) bool { return func(c *html.Node) bool { return c.Data == tag } }
			return hasNode(n, is("h1")) || !hasNode(p, is("article")) && !hasNode(n, is("nav")) && !mostlyLinks(n) && (n.Data != "footer" || !siteFooter(n))
		}
	}
	return false
}

// rePostingLink: a link that belongs to the posting itself.
var rePostingLink = regexp.MustCompile(`\b(apply|basvur\w*|pdf|download|indir\w*|share|paylas\w*|print|yazdir\w*|save|kaydet\w*)\b`)

// siteFooter: legal pages or other postings are linked, or the site signs.
func siteFooter(n *html.Node) bool {
	links := 0
	for c := range n.Descendants() {
		if pageLink(c) && !rePostingLink.MatchString(textnorm.Fold(nodeText(c))) {
			links++
		}
	}
	return links > 1 || strings.Contains(nodeText(n), "©")
}

func pageLink(n *html.Node) bool {
	return n.Data == "a" && !slices.ContainsFunc(n.Attr, func(a html.Attribute) bool {
		return a.Key == "href" && (strings.HasPrefix(a.Val, "mailto:") || strings.HasPrefix(a.Val, "tel:"))
	})
}

// mostlyLinks: a menu. The employer may be a link too, and an address to write to
// is none.
func mostlyLinks(n *html.Node) bool {
	links := 0
	for c := range n.Descendants() {
		if pageLink(c) {
			links += len(textnorm.Collapse(nodeText(c)))
		}
	}
	return links*2 > len(textnorm.Collapse(nodeText(n)))
}

// pageForm: ASP.NET puts the whole page into one form, which has this field.
func pageForm(n *html.Node) bool {
	return hasNode(n, func(c *html.Node) bool {
		return c.Data == "input" && slices.ContainsFunc(c.Attr, func(a html.Attribute) bool { return a.Key == "name" && a.Val == "__VIEWSTATE" })
	})
}

func hasNode(n *html.Node, match func(*html.Node) bool) bool {
	for c := range n.Descendants() {
		if c.Type == html.ElementNode && match(c) {
			return true
		}
	}
	return false
}

func nodeText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

func tidy(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if l = textnorm.Collapse(l); l != "" {
			out = append(out, l)
		}
	}
	t := strings.Join(out, "\n")
	if len(t) > MaxTextChars {
		t = strings.ToValidUTF8(t[:MaxTextChars], "") // the cut may split a letter
	}
	return t
}
