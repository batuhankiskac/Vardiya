package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A board with fewer pages than max_pages answers 404 after the last page
// (WordPress feeds do). The whole fetch fails, on every run.
func TestBughuntR17CDeclEndOfPages(t *testing.T) {
	for name, end := range map[string]func(http.ResponseWriter){
		"404":     func(w http.ResponseWriter) { w.WriteHeader(404) },
		"no list": func(w http.ResponseWriter) { fmt.Fprint(w, `{"jobs":null}`) },
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Query().Get("page")
			if p > "2" {
				end(w)
				return
			}
			fmt.Fprintf(w, `{"jobs":[{"t":"A%[1]s","u":"/a%[1]s"},{"t":"B%[1]s","u":"/b%[1]s"}]}`, p)
		}))
		d, err := ParseDef([]byte("id: demo\nname: D\nkind: json\nrequest:\n  url: " + srv.URL + "/api?page={page}\n  max_pages: 5\n  page_size: 2\nitems: jobs\nfields:\n  title: t\n  url: u\n"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := (&Declarative{Def: d}).Fetch(context.Background(), srv.Client(), Request{Company: d.Company()})
		if err != nil || len(res.Jobs) != 4 {
			t.Errorf("%s: %d jobs, err %v; want the 4 postings of pages 1 and 2", name, len(res.Jobs), err)
		}
		srv.Close()
	}
}

// An RSS item with both <link> and an alternate <atom:link>: the two are
// joined into one broken address.
func TestBughuntR17CDeclTwoLinks(t *testing.T) {
	items, err := rssItems([]byte(`<rss xmlns:atom="http://www.w3.org/2005/Atom"><channel><item><title>Nurse</title><link>https://example.com/1</link><atom:link rel="alternate" href="https://example.com/1"/></item></channel></rss>`))
	if err != nil {
		t.Fatal(err)
	}
	a := &Declarative{Def: &Def{Name: "D", Fields: DefFields{Title: Paths{"title"}, URL: Paths{"link"}}}}
	rj, ok := a.mapItem(items[0], "https://example.com/feed")
	if !ok || strings.Contains(rj.URL, ",") {
		t.Errorf("url = %q", rj.URL)
	}
}
