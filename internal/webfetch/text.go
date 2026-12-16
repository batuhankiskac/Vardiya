package webfetch

import (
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

// ReadableText returns the page's main text (the <main> or <article> element
// when present, else the body) with navigation, scripts and forms removed,
// block elements separated by newlines.
func ReadableText(doc string) (PageMeta, string) {
	var meta PageMeta
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return meta, ""
	}
	var body, main, article *html.Node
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
				if meta.H1 == "" {
					meta.H1 = textnorm.Collapse(nodeText(n))
				}
			case "body":
				if body == nil {
					body = n
				}
			case "main":
				if main == nil {
					main = n
				}
			case "article":
				if article == nil {
					article = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	start := main
	if start == nil {
		start = article
	}
	if start == nil {
		start = body
	}
	if start == nil {
		return meta, ""
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && skipTags[n.Data] {
			return
		}
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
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
	return meta, tidy(sb.String())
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
		t = t[:MaxTextChars]
	}
	return t
}
