package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The board renames its link field: every posting comes back without a URL.
// The collector drops them all and then closes every job of the board.
func TestBughuntR13BUnusableListingClosesBoard(t *testing.T) {
	field := "absolute_url"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"jobs":[{"id":1,"title":"Accountant",%[1]q:"https://example.com/1"},{"id":2,"title":"Nurse",%[1]q:"https://example.com/2"}]}`, field)
	}))
	defer srv.Close()
	ctx := context.Background()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSGreenhouse, Board: "ornek"}
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	c := New(st, sources.Registry{model.ATSGreenhouse: &sources.Greenhouse{BaseURL: srv.URL}}, Options{Client: srv.Client()})
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != 2 {
		t.Fatalf("setup: %d open jobs", n)
	}
	field = "job_url"
	p, err := c.FetchCompanies(ctx, "ornek")
	if err != nil {
		t.Fatal(err)
	}
	if n := bhOpen(t, st); n != 2 || p.Failed != 1 {
		t.Errorf("open jobs = %d (want 2), failed sources = %d (want 1): the board still lists both postings", n, p.Failed)
	}
}

// Detail slots go to postings whose employer matches the keyword, the
// collector then drops those because it looks at the title only. They never
// become known, so they take every slot again on each run.
func TestBughuntR13BKeywordEmployersStarveMatches(t *testing.T) {
	var list strings.Builder
	card := func(id int, title, company string) {
		fmt.Fprintf(&list, `<div class="cv-job-box"><a data-job-detail-link href="/x/ilan-%d">%s</a><a class="company">%s</a></div>`, id, title, company)
	}
	for i := range 10 {
		card(100+i, fmt.Sprintf("Muhasebe Elemanı %d", i), "Kale Güvenlik A.Ş.")
	}
	card(200, "Güvenlik Görevlisi", "Örnek Holding")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/is-ilanlari" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("<html><body>" + list.String() + "</body></html>"))
	}))
	defer srv.Close()
	ctx := context.Background()
	co := model.Company{Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV, Board: "feed", Keywords: []string{"güvenlik"}}
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	c := New(st, sources.Registry{model.ATSSecretCV: &sources.SecretCV{BaseURL: srv.URL, DetailLimit: 10}}, Options{Client: srv.Client()})
	for range 3 {
		bhFetch(t, c, "secretcv")
	}
	if n := bhOpen(t, st); n != 1 {
		t.Errorf("open jobs = %d, want 1: the only posting whose title matches never arrives", n)
	}
}
