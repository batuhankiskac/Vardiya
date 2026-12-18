package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func platformFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../sources/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSecretCVRefreshPreservesDetailAndProvenance(t *testing.T) {
	const detailPath = "/mcdonald-s-turkey/maslak-1453-misafir-deneyim-lideri-is-ilanlari-1888946"
	detailReqs := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/is-ilanlari/staj-is-ilanlari":
			w.Write(platformFixture(t, "secretcv_list.html"))
		case detailPath:
			detailReqs++
			w.Write(platformFixture(t, "secretcv_detail.html"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "secretcv.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	co := model.Company{Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV, Board: "feed",
		Queries: []string{"is-ilanlari/staj-is-ilanlari"}, Keywords: []string{"misafir"}}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	adapter := &sources.SecretCV{BaseURL: srv.URL, SiteURL: "https://www.secretcv.com", DetailLimit: 1}
	c := New(st, sources.Registry{model.ATSSecretCV: adapter}, Options{Client: srv.Client(), Now: func() time.Time { return now }})

	if p, err := c.FetchAll(ctx); err != nil || p.Failed != 0 || p.NewJobs != 1 {
		t.Fatalf("first run: %+v %v", p, err)
	}
	list, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 10})
	if err != nil || list.Total != 1 {
		t.Fatalf("first run jobs: %d %v", list.Total, err)
	}
	id := list.Items[0].ID
	got, err := st.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.DescriptionHTML, "Espresso") || got.PostedAt == "" || got.DeadlineAt == "" {
		t.Errorf("detail not stored: desc=%q posted=%q deadline=%q", got.DescriptionHTML, got.PostedAt, got.DeadlineAt)
	}
	for _, field := range []string{"posted_at", "deadline", "employment_type", "city", "country"} {
		if got.FieldSrc[field] != store.SrcJSONLD {
			t.Errorf("first run field_src[%s] = %q want jsonld (all: %v)", field, got.FieldSrc[field], got.FieldSrc)
		}
	}

	// Known posting is refreshed from the listing only; detail and
	// provenance must survive and the feed must not close it or re-detail it.
	now = now.Add(time.Hour)
	before := got
	if _, err := c.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	if detailReqs != 1 {
		t.Errorf("known refresh requested detail again: %d", detailReqs)
	}
	got, err = st.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Closed || got.DescriptionHTML != before.DescriptionHTML || got.PostedAt != before.PostedAt || got.DeadlineAt != before.DeadlineAt {
		t.Errorf("listing refresh erased stored detail: %+v", got)
	}
	for _, field := range []string{"posted_at", "deadline", "employment_type", "city", "country"} {
		if got.FieldSrc[field] != store.SrcJSONLD {
			t.Errorf("refresh field_src[%s] = %q want jsonld (all: %v)", field, got.FieldSrc[field], got.FieldSrc)
		}
	}
}

func TestISKURDetailCapProgressAndFeedNoClose(t *testing.T) {
	detailReqs := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/Istihdam/AcikIsIlanAra.aspx" && r.Method == http.MethodGet:
			w.Write(platformFixture(t, "iskur_form.html"))
		case r.URL.Path == "/Istihdam/AcikIsIlanAra.aspx" && r.Method == http.MethodPost:
			w.Write(platformFixture(t, "iskur_search.html"))
		case r.URL.Path == "/Istihdam/AcikIsIlanDetay.aspx" && r.Method == http.MethodGet:
			detailReqs++
			w.Write(platformFixture(t, "iskur_detail.html"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "iskur.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	co := model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed",
		Queries: []string{"yazılım"}, Keywords: []string{"yazılım", "bilgi işlem"}}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	adapter := &sources.ISKUR{BaseURL: srv.URL, SiteURL: "https://esube.iskur.gov.tr", DetailLimit: 1}
	c := New(st, sources.Registry{model.ATSISKUR: adapter}, Options{Client: srv.Client(), Now: func() time.Time { return now }})

	// First run stores only the one posting whose detail fit under the cap.
	if p, err := c.FetchAll(ctx); err != nil || p.Failed != 0 || p.NewJobs != 1 {
		t.Fatalf("first run: %+v %v", p, err)
	}
	if detailReqs != 1 {
		t.Fatalf("first run details = %d, want 1", detailReqs)
	}
	run := func() []model.Job {
		t.Helper()
		list, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		jobs := make([]model.Job, 0, len(list.Items))
		for _, it := range list.Items {
			j, err := st.GetJob(ctx, it.ID)
			if err != nil {
				t.Fatal(err)
			}
			jobs = append(jobs, j)
		}
		return jobs
	}
	first := run()
	if len(first) != 1 || first[0].DescriptionHTML == "" || first[0].Closed {
		t.Fatalf("first run jobs = %+v", first)
	}

	// Second run: the known row refreshes from the listing while the next new
	// row gets its detail (so it is not starved by the cap).
	now = now.Add(time.Hour)
	if _, err := c.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	if detailReqs != 2 {
		t.Fatalf("second run details = %d, want 2", detailReqs)
	}
	jobs := run()
	if len(jobs) != 2 {
		t.Fatalf("second run jobs = %d, want 2", len(jobs))
	}
	for _, j := range jobs {
		if j.DescriptionHTML == "" || j.Closed {
			t.Errorf("job missing detail or closed after cap progress: %+v", j)
		}
	}

	// Third run: both are known, so no detail requests; listing-only refresh
	// keeps both descriptions and the feed does not close anything.
	now = now.Add(time.Hour)
	if _, err := c.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	if detailReqs != 2 {
		t.Errorf("known-only run details = %d, want 2", detailReqs)
	}
	jobs = run()
	if len(jobs) != 2 {
		t.Fatalf("third run jobs = %d, want 2", len(jobs))
	}
	for _, j := range jobs {
		if j.DescriptionHTML == "" || j.Closed {
			t.Errorf("listing-only refresh lost detail or closed job: %+v", j)
		}
	}
	var closed int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE closed = 1`).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed != 0 {
		t.Errorf("closed jobs = %d, want 0 for feed refresh", closed)
	}
}
