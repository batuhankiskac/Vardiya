package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Postings beyond the detail cap must get a description on a later run.
func TestBughuntSR1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			var items []string
			for i := 1; i <= 3; i++ {
				items = append(items, fmt.Sprintf(`{"id":%d,"title":"Hemsire %d","jobUrl":"/i/%d"}`, i, i, i))
			}
			fmt.Fprintf(w, `{"data":{"jobs":{"items":[%s]}}}`, strings.Join(items, ","))
			return
		}
		fmt.Fprint(w, `{"data":{"jobGeneralInformation":{"qualificationsWithHtml":"<p>x</p>"}}}`)
	}))
	defer srv.Close()
	k := &Kariyer{BaseURL: srv.URL, SiteURL: srv.URL, PageSize: 3, DetailLimit: 2}
	known, described := map[string]bool{}, map[string]bool{}
	for run := 0; run < 3; run++ {
		res, err := k.Fetch(context.Background(), srv.Client(), Request{Known: known})
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range res.Jobs {
			known[j.SourceID] = true
			if j.DescriptionHTML != "" {
				described[j.SourceID] = true
			}
		}
	}
	if len(described) != 3 {
		t.Errorf("described %d of 3 postings after 3 runs", len(described))
	}
}

func TestBughuntSR2(t *testing.T) {
	j, ok := ParseHNComment(hnItem{ID: 1, Text: "Acme Widgets | Backend Engineer | New York | ONSITE (no remote)<p>Hello"})
	if !ok || j.RemoteHint != "onsite" {
		t.Errorf("RemoteHint = %q, want onsite", j.RemoteHint)
	}
}
