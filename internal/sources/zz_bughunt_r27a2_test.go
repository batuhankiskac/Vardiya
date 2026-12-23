package sources

import (
	"strings"
	"testing"
)

// WF-19: Atom content of type xhtml is markup, not empty text.
func TestBughuntR27AAtomXHTML(t *testing.T) {
	items, err := rssItems([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"><entry><title type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml">Cook <b>&amp; baker</b></div></title>
	<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Makes <a href="https://x.test/?a=1&amp;b=2">bread</a> &lt;daily&gt;</p>end</div></content><link href="https://x.test/1"/></entry>
	<entry><title>Second</title><content type="html">&lt;p&gt;x&lt;/p&gt;</content></entry></feed>`))
	if err != nil || len(items) != 2 {
		t.Fatal(err, len(items))
	}
	if got := items[0].text(Paths{"title"}); got != "Cook & baker" {
		t.Errorf("title %q", got)
	}
	want := `<div><p>Makes <a href="https://x.test/?a=1&amp;b=2">bread</a> &lt;daily&gt;</p>end</div>`
	if got := strings.TrimSpace(items[0].text(Paths{"content"})); got != want {
		t.Errorf("content %q", got)
	}
	if items[0].text(Paths{"link@href"}) != "https://x.test/1" || items[1].text(Paths{"content"}) != "<p>x</p>" || items[1].text(Paths{"title"}) != "Second" {
		t.Error("the elements after it are read wrongly")
	}
}
