package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r17cCollector(t *testing.T, co model.Company, src sources.Source, srv *httptest.Server) (*Collector, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SyncCompanies(context.Background(), []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	return New(st, sources.Registry{co.ATS: src}, Options{Client: srv.Client()}), st
}

// The board renames its id field. Every posting then has the same id, the
// single job_sources row moves from job to job, and each job it leaves is
// closed: one of three jobs stays open, the source is green.
func TestBughuntR17CMissingIDsCloseBoard(t *testing.T) {
	field := "id"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"jobs":[{%[1]q:1,"title":"Accountant","absolute_url":"https://example.com/1"},
			{%[1]q:2,"title":"Nurse","absolute_url":"https://example.com/2"},{%[1]q:3,"title":"Driver","absolute_url":"https://example.com/3"}]}`, field)
	}))
	defer srv.Close()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSGreenhouse, Board: "ornek"}
	c, st := r17cCollector(t, co, &sources.Greenhouse{BaseURL: srv.URL}, srv)
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != 3 {
		t.Fatalf("setup: %d", n)
	}
	field = "job_id"
	p, _ := c.FetchCompanies(context.Background(), "ornek")
	if n := bhOpen(t, st); n != 3 {
		t.Errorf("open = %d, want 3 (failed sources %d)", n, p.Failed)
	}
}

// SmartRecruiters returns short pages (60 of 100): the adapter still jumps by
// 100 and takes 120 of 200 postings for the whole board.
func TestBughuntR17CSmartRecruitersShortPages(t *testing.T) {
	const total = 200
	size := 100
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/companies/ornek/postings", func(w http.ResponseWriter, r *http.Request) {
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		content := []map[string]any{}
		for i := off; i < min(off+size, total); i++ {
			content = append(content, map[string]any{"id": strconv.Itoa(1000 + i), "name": fmt.Sprintf("Role %d", i)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"totalFound": total, "content": content})
	})
	mux.HandleFunc("/v1/companies/ornek/postings/{id}", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSSmartRecruiters, Board: "ornek"}
	c, st := r17cCollector(t, co, &sources.SmartRecruiters{BaseURL: srv.URL}, srv)
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != total {
		t.Fatalf("setup: %d", n)
	}
	size = 60
	p, _ := c.FetchCompanies(context.Background(), "ornek")
	if n := bhOpen(t, st); n != total {
		t.Errorf("open = %d, want %d (failed sources %d)", n, total, p.Failed)
	}
}

// Passing checks: 5xx, 429 and a cut body never close anything.
func TestBughuntR17CFailuresKeepJobs(t *testing.T) {
	const good = `[{"id":"a","text":"Accountant","hostedUrl":"https://example.com/a"},{"id":"b","text":"Nurse","hostedUrl":"https://example.com/b"}]`
	mode := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "500", "503", "429", "403", "404":
			n, _ := strconv.Atoi(mode)
			w.WriteHeader(n)
		case "cut":
			w.Header().Set("Content-Length", strconv.Itoa(len(good)))
			fmt.Fprint(w, good[:80])
		case "304":
			w.WriteHeader(304)
		default:
			w.Header().Set("ETag", `"1"`)
			fmt.Fprint(w, good)
		}
	}))
	defer srv.Close()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	c, st := r17cCollector(t, co, &sources.Lever{BaseURL: srv.URL}, srv)
	bhFetch(t, c, "ornek")
	for _, mode = range []string{"500", "503", "429", "403", "404", "cut", "304"} {
		_, _ = c.FetchCompanies(context.Background(), "ornek")
		if n := bhOpen(t, st); n != 2 {
			t.Errorf("%s: open = %d", mode, n)
		}
		if e, _, _ := st.Validators(context.Background(), "ornek"); e != `"1"` {
			t.Errorf("%s: etag lost: %q", mode, e)
		}
	}
}
