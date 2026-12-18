package sources

import (
	"strings"

	xhtml "golang.org/x/net/html"
)

// Shared HTML helpers for the Turkish platform adapters (SecretCV, İŞKUR).
// The pages are public HTML; parsing is defensive: malformed rows are skipped
// and every list is capped by the caller.

func parseHTML(doc string) *xhtml.Node {
	n, err := xhtml.Parse(strings.NewReader(doc))
	if err != nil {
		return nil
	}
	return n
}

// walkHTML visits n and its descendants depth-first until fn returns false.
// It returns false when the walk was stopped.
func walkHTML(n *xhtml.Node, fn func(*xhtml.Node) bool) bool {
	if n == nil {
		return true
	}
	if !fn(n) {
		return false
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if !walkHTML(c, fn) {
			return false
		}
	}
	return true
}

func htmlAttr(n *xhtml.Node, key string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func htmlHasAttr(n *xhtml.Node, key string) bool {
	_, ok := htmlAttr(n, key)
	return ok
}

func htmlClassHas(n *xhtml.Node, class string) bool {
	v, ok := htmlAttr(n, "class")
	if !ok {
		return false
	}
	for _, f := range strings.Fields(v) {
		if f == class {
			return true
		}
	}
	return false
}

// htmlText returns the collapsed text of n and its descendants.
func htmlText(n *xhtml.Node) string {
	var b strings.Builder
	var collect func(*xhtml.Node)
	collect = func(x *xhtml.Node) {
		if x.Type == xhtml.TextNode {
			b.WriteString(x.Data)
			return
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// htmlInner renders the children of n back to HTML.
func htmlInner(n *xhtml.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = xhtml.Render(&b, c)
	}
	return b.String()
}

// htmlAncestor returns the nearest ancestor of n matching pred.
func htmlAncestor(n *xhtml.Node, pred func(*xhtml.Node) bool) *xhtml.Node {
	for p := n; p != nil; p = p.Parent {
		if pred(p) {
			return p
		}
	}
	return nil
}

// htmlDescendants returns the first descendant of n matching pred.
func htmlDescendant(n *xhtml.Node, pred func(*xhtml.Node) bool) *xhtml.Node {
	var found *xhtml.Node
	walkHTML(n, func(x *xhtml.Node) bool {
		if x == n {
			return true
		}
		if pred(x) {
			found = x
			return false
		}
		return true
	})
	return found
}
