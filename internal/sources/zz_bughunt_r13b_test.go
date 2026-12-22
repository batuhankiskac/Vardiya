package sources

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A maintenance page served with status 200 in place of the unfiltered listing
// is recorded as a successful fetch without postings.
func TestBughuntR13BFeedMaintenancePage(t *testing.T) {
	const page = `<!DOCTYPE html><html><head><title>Maintenance</title></head><body><h1>We will be back soon</h1></body></html>`
	form, err := os.ReadFile("testdata/iskur_form.html")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "AcikIsIlanAra.aspx") {
			_, _ = w.Write(form) // İŞKUR: the form still loads, the search does not
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	decl := &Declarative{Def: &Def{ID: "ornek", Name: "Ornek", Kind: "rss", Request: DefRequest{URL: srv.URL + "/feed"},
		Fields: DefFields{Title: Paths{"title"}, URL: Paths{"link"}}}}
	for name, s := range map[string]Source{
		"secretcv":       &SecretCV{BaseURL: srv.URL},
		"iskur":          &ISKUR{BaseURL: srv.URL},
		"weworkremotely": &WeWorkRemotely{BaseURL: srv.URL},
		"declarative":    decl,
	} {
		t.Run(name, func(t *testing.T) {
			res, err := s.Fetch(t.Context(), srv.Client(), Request{Company: model.Company{Slug: name, ATS: s.ATS()}})
			if err == nil {
				t.Errorf("a maintenance page is recorded as a successful fetch with %d jobs", len(res.Jobs))
			}
		})
	}
}

// Page 2 of a board is read only after the up to 100 detail requests of page 1
// (at least 100 s in the app). A posting taken down meanwhile moves the rest up
// by one, and one posting that is still online is missed.
func TestBughuntR13BSmartRecruitersListingMoves(t *testing.T) {
	online := make([]string, 0, 150)
	for i := range 150 {
		online = append(online, fmt.Sprint("p", i))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := strings.CutPrefix(r.URL.Path, "/v1/companies/x/postings/"); ok {
			if id == "p50" {
				online = append(online[:10:10], online[11:]...) // p10 is taken down
			}
			_, _ = w.Write([]byte(`{}`))
			return
		}
		var off int
		_, _ = fmt.Sscan(r.URL.Query().Get("offset"), &off)
		var rows []string
		for _, id := range online[min(off, len(online)):min(off+100, len(online))] {
			rows = append(rows, fmt.Sprintf(`{"id":%q,"name":"Job %s"}`, id, id))
		}
		_, _ = fmt.Fprintf(w, `{"totalFound":%d,"content":[%s]}`, len(online), strings.Join(rows, ","))
	}))
	defer srv.Close()
	res, err := (&SmartRecruiters{BaseURL: srv.URL}).Fetch(t.Context(), srv.Client(), Request{Company: model.Company{Board: "x"}})
	if err != nil {
		return // refusing the listing is fine too
	}
	got := map[string]bool{}
	for _, j := range res.Jobs {
		got[j.SourceID] = true
	}
	for _, id := range online {
		if !got[id] {
			t.Errorf("%s is online but missing from a listing reported as complete: its job gets closed", id)
		}
	}
}
