package sources_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r6bServer(t *testing.T, h func(path, query, body string) (int, string)) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		code, out := h(r.URL.Path, r.URL.RawQuery, string(b))
		w.WriteHeader(code)
		io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBughuntR6bKKSecondRunKeepsCallText(t *testing.T) {
	ctx := context.Background()
	srv := r6bServer(t, func(p, _, _ string) (int, string) {
		if strings.HasSuffix(p, "GetIseAlimPage") {
			return 200, `{"searchIlan":[{"guid":"g1","kurumAdi":"Ankara Üniversitesi","ilanBaslik":"Sözleşmeli Personel Alımı","ilanTipi":1,"ilanTuru":"Sözleşmeli","bitTarih":"2027-02-01T23:59:00"}]}`
		}
		return 200, `{"ilanMetni":"Başvuru şartları: KPSS P3 en az 70 puan."}`
	})
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	co := model.Company{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	col := collect.New(st, sources.Registry{model.ATSKariyerKapisi: &sources.KariyerKapisi{APIURL: srv.URL, SiteURL: srv.URL}}, collect.Options{Client: srv.Client()})
	for run := 1; run <= 2; run++ {
		p, err := col.FetchCompanies(ctx, co.Slug)
		if err != nil || p.Failed != 0 {
			t.Fatal(err, p.LastError)
		}
		j, err := st.GetJob(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(j.DescriptionText, "KPSS") {
			t.Errorf("run %d: call text lost: %q", run, j.DescriptionText)
		}
	}
}

func TestBughuntR6bFailedDetailIsRetried(t *testing.T) {
	details := 0
	srv := r6bServer(t, func(p, _, _ string) (int, string) {
		if p == "/search" {
			return 200, `{"data":{"jobs":{"items":[{"id":7,"title":"Hemşire","jobUrl":"/is-ilani/7"}]}}}`
		}
		details++
		if details == 1 {
			return 429, ""
		}
		return 200, `{"data":{"jobGeneralInformation":{"qualificationsWithHtml":"<p>x</p>"}}}`
	})
	k := &sources.Kariyer{BaseURL: srv.URL, SiteURL: srv.URL, PageSize: 25, DetailLimit: 20}
	req := sources.Request{Company: model.Company{}, Known: map[string]bool{}, Thin: map[string]bool{}}
	r1, err := k.Fetch(context.Background(), srv.Client(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range r1.Jobs { // the collector stores these; they become Known
		req.Known[j.SourceID] = true
		req.Thin[j.SourceID] = j.DescriptionHTML == ""
	}
	r2, err := k.Fetch(context.Background(), srv.Client(), req)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, j := range append(r1.Jobs, r2.Jobs...) {
		got += j.DescriptionHTML
	}
	if got == "" {
		t.Errorf("after one 429 the description is never fetched again (detail requests: %d)", details)
	}
}

func TestBughuntR6bLeverSalaryInterval(t *testing.T) {
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `[{"id":"a","text":"Backend Engineer","salaryRange":{"min":900000,"max":1200000,"currency":"TRY","interval":"per-year-salary"}}]`
	})
	res, err := (&sources.Lever{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), sources.Request{})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := salary.Parse(res.Jobs[0].SalaryText)
	if !ok || r.Period != salary.Year {
		lo, hi := r.Monthly()
		t.Errorf("%q parsed as period %q: monthly %.0f-%.0f (ok=%v)", res.Jobs[0].SalaryText, r.Period, lo, hi, ok)
	}
}

func TestBughuntR6bDeclOverlappingQueryPaging(t *testing.T) {
	item := func(id string) string {
		return `{"id":"` + id + `","t":"Job ` + id + `","u":"https://example.com/` + id + `"}`
	}
	srv := r6bServer(t, func(_, q, _ string) (int, string) {
		switch q {
		case "q=java&page=1":
			return 200, "[" + item("1") + "," + item("2") + "]"
		case "q=backend&page=1": // same newest postings as "java"
			return 200, "[" + item("1") + "," + item("2") + "]"
		case "q=backend&page=2":
			return 200, "[" + item("3") + "]"
		}
		return 200, "[]"
	})
	d := &sources.Def{ID: "xx", Name: "X", Kind: "json",
		Request: sources.DefRequest{URL: srv.URL + "/?q={query}&page={page}", MaxPages: 3},
		Fields:  sources.DefFields{ID: sources.Paths{"id"}, Title: sources.Paths{"t"}, URL: sources.Paths{"u"}},
		Queries: []string{"java", "backend"}}
	res, err := (&sources.Declarative{Def: d}).Fetch(context.Background(), srv.Client(), sources.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Jobs) != 3 {
		t.Errorf("got %d jobs, want 3 (page 2 of the second query never requested)", len(res.Jobs))
	}
}

func TestBughuntR6bHNNoInterns(t *testing.T) {
	srv := r6bServer(t, func(p, _, _ string) (int, string) {
		if strings.Contains(p, "search") {
			return 200, `{"hits":[{"objectID":"1","title":"Ask HN: Who is hiring? (December 2026)"}]}`
		}
		return 200, `{"children":[{"id":5,"text":"Acme | Senior Backend Engineer | Berlin | Full-time<p>Please note: we are not hiring interns."}]}`
	})
	res, err := (&sources.HackerNews{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), sources.Request{})
	if err != nil || len(res.Jobs) != 1 {
		t.Fatal(err, res.Jobs)
	}
	if res.Jobs[0].EmploymentHint == model.EmploymentInternship {
		t.Errorf("senior full-time role marked internship")
	}
}

func TestBughuntR6bSalaryTextRounding(t *testing.T) {
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `{"jobs":[{"guid":"https://h/1","title":"Dev","minSalary":4500,"maxSalary":5500,"currency":"EUR"}]}`
	})
	res, err := (&sources.Himalayas{BaseURL: srv.URL, MaxPages: 1}).Fetch(context.Background(), srv.Client(), sources.Request{})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := salary.Parse(res.Jobs[0].SalaryText)
	if r.Min != 4500 || r.Max != 5500 {
		t.Errorf("4500-5500 became %q -> %.0f-%.0f", res.Jobs[0].SalaryText, r.Min, r.Max)
	}
}
