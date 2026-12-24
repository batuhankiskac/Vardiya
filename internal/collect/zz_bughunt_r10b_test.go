package collect

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r10bSource struct {
	bhSource
	during func()
}

func (s *r10bSource) Fetch(ctx context.Context, d sources.Doer, r sources.Request) (sources.Result, error) {
	res, err := s.bhSource.Fetch(ctx, d, r)
	if s.during != nil {
		s.during()
		s.during = nil
	}
	return res, err
}

// The keyword filter is changed while the board is being fetched.
func TestBughuntR10BFilterChangedDuringFetch(t *testing.T) {
	ctx := context.Background()
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	src := &r10bSource{bhSource: bhSource{ats: model.ATSLever, etag: true, jobs: []sources.RawJob{
		{SourceID: "1", Title: "Accountant", URL: "https://example.com/1"},
		{SourceID: "2", Title: "Nurse", URL: "https://example.com/2"}}}}
	src.during = func() {
		if err := st.SetCompanyConfig(ctx, "ornek", []string{"nurse"}, nil); err != nil {
			t.Error(err)
		}
	}
	c := New(st, sources.Registry{model.ATSLever: src}, Options{Client: bhDoer{}})
	bhFetch(t, c, "ornek") // the filter changes meanwhile
	bhFetch(t, c, "ornek") // must apply the new filter
	if n := bhOpen(t, st); n != 1 {
		t.Errorf("open jobs after the new filter = %d, want 1 (old ETag saved over the reset: 304)", n)
	}
}

func TestBughuntR10BContractTitleKeepsBoardType(t *testing.T) {
	for _, title := range []string{"Contract Manager", "Senior Contract Specialist", "Contractor Safety Lead"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentFullTime {
			t.Errorf("%q with board type full_time = %q", title, got)
		}
	}
	if got := ClassifyEmployment("Executive (Fixed-term)", model.EmploymentFullTime); got != model.EmploymentContract {
		t.Errorf("fixed-term = %q", got)
	}
}

func TestBughuntR10BTableCellsStaySeparate(t *testing.T) {
	got := htmlToText(SanitizeHTML(`<table><tr><td>Lokasyon</td><td>İstanbul</td></tr><tr><th>Maaş</th><td>45.000 TL</td></tr></table>`))
	if strings.Contains(got, "Lokasyonİstanbul") || strings.Contains(got, "Maaş45.000") {
		t.Errorf("cells glued: %q", got)
	}
}

func TestBughuntR10BDefinitionListStaysSeparate(t *testing.T) {
	got := htmlToText(SanitizeHTML(`<dl><dt>Lokasyon</dt><dd>İstanbul</dd></dl><section>Bir</section><section>İki</section>`))
	if strings.Contains(got, "Lokasyonİstanbul") || strings.Contains(got, "Birİki") {
		t.Errorf("blocks glued: %q", got)
	}
}

// Ashby: primary location without a known city, Istanbul as a second one.
func TestBughuntR10BCityAndCountryAgree(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jobs":[{"id":"1","title":"Accountant","jobUrl":"https://jobs.example.com/1","location":"Remote - Germany",
		 "secondaryLocations":[{"location":"Istanbul"}],"address":{"postalAddress":{"addressCountry":"Germany"}}}]}`))
	}))
	defer srv.Close()
	res, err := (&sources.Ashby{BaseURL: srv.URL}).Fetch(context.Background(), http.DefaultClient, sources.Request{Company: model.Company{Board: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	j := Normalize(model.Company{Slug: "x", Name: "X", ATS: model.ATSAshby}, res.Jobs[0])
	if j.City == "İstanbul" && j.Country != "TR" {
		t.Errorf("stored place = %s, %s", j.City, j.Country)
	}
}

func TestBughuntR10BCityNameKeepsDottedI(t *testing.T) {
	for _, c := range []string{"İzmit", "İskenderun", "İnegöl"} {
		if got, _ := contract.ResolvePlace(c, c, "TR"); got != c {
			t.Errorf("city %q stored as %q", c, got)
		}
	}
	for in, want := range map[string]string{"KIRIKKALE": "Kırıkkale", "BALIKESİR": "Balıkesir"} {
		if got, _ := contract.ResolvePlace(in, in, "TR"); got != want {
			t.Errorf("city %q stored as %q, want %q", in, got, want)
		}
	}
}

// 200 with an error object instead of the listing.
func TestBughuntR10BErrorObjectClosesBoard(t *testing.T) {
	bad := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if bad {
			w.Write([]byte(`{"error":"Service temporarily unavailable"}`))
			return
		}
		jobs := []map[string]any{{"id": 1, "title": "Accountant", "absolute_url": "https://example.com/1", "jobUrl": "https://example.com/1",
			"url": "https://example.com/1", "careers_url": "https://example.com/1", "shortcode": "A"}}
		if strings.Contains(r.URL.Path, "posting-api") {
			jobs[0]["id"] = "1"
		}
		json.NewEncoder(w).Encode(map[string]any{"jobs": jobs, "offers": jobs})
	}))
	defer srv.Close()
	for _, src := range []sources.Source{&sources.Greenhouse{BaseURL: srv.URL}, &sources.Ashby{BaseURL: srv.URL},
		&sources.Workable{BaseURL: srv.URL}, &sources.Recruitee{BaseURLPattern: srv.URL + "/%s"}} {
		t.Run(string(src.ATS()), func(t *testing.T) {
			ctx := context.Background()
			bad = false
			st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.SyncCompanies(ctx, []model.Company{{Slug: "x", Name: "X", ATS: src.ATS(), Board: "x"}}); err != nil {
				t.Fatal(err)
			}
			c := New(st, sources.Registry{src.ATS(): src}, Options{Client: http.DefaultClient})
			bhFetch(t, c, "x")
			if bhOpen(t, st) != 1 {
				t.Fatal("setup: no job")
			}
			bad = true
			p, _ := c.FetchCompanies(ctx, "x")
			if n := bhOpen(t, st); n != 1 || p.Failed != 1 {
				t.Errorf("after an error object: open jobs = %d, failed = %d; want 1 and 1", n, p.Failed)
			}
		})
	}
}

// İŞKUR hides the employer, so equal titles in one city are different jobs.
func TestBughuntR10BIskurPostingsAreNotOneJob(t *testing.T) {
	co := model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "iskur"}
	st, c := bhSetup(t, co, &bhSource{ats: model.ATSISKUR, jobs: []sources.RawJob{
		{SourceID: "00001", Title: "Garson", Company: "İŞKUR", LocationText: "İstanbul", CityHint: "İstanbul", URL: "https://example.com/1", DescriptionHTML: "Otel, 20 kişi, Beşiktaş", DeadlineAt: "2026-12-24T20:59:59Z"},
		{SourceID: "00002", Title: "Garson", Company: "İŞKUR", LocationText: "İstanbul", CityHint: "İstanbul", URL: "https://example.com/2", DescriptionHTML: "Lokanta, Pendik", DeadlineAt: "2027-01-10T20:59:59Z"},
	}})
	bhFetch(t, c, "iskur")
	if n := bhOpen(t, st); n != 2 {
		t.Errorf("open jobs = %d, want 2 (two employers' postings merged)", n)
	}
}

// A feed copy of an employer's own posting replaces the employer's links.
func TestBughuntR10BFeedCopyKeepsEmployerPosting(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"},
		{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"}}); err != nil {
		t.Fatal(err)
	}
	long := "<p>" + strings.Repeat("Full description of the employer. ", 20) + "</p>"
	c := New(st, sources.Registry{
		model.ATSLever:    &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "1", Title: "Accountant", URL: "https://jobs.lever.co/acme/1", ApplyURL: "https://jobs.lever.co/acme/1/apply", DescriptionHTML: long}}},
		model.ATSRemoteOK: &bhSource{ats: model.ATSRemoteOK, jobs: []sources.RawJob{{SourceID: "9", Title: "Accountant", Company: "Acme", URL: "https://remoteok.com/9", DescriptionHTML: "<p>Short teaser</p>"}}},
	}, Options{Client: bhDoer{}})
	bhFetch(t, c, "acme")
	bhFetch(t, c, "remoteok")
	l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 5})
	if l.Total != 1 {
		t.Fatalf("jobs = %d", l.Total)
	}
	j, _ := st.GetJob(ctx, l.Items[0].ID)
	if j.ApplyURL != "https://jobs.lever.co/acme/1/apply" || len(j.DescriptionText) < 100 {
		t.Errorf("after the feed copy: source=%s url=%q applyUrl=%q description=%q", j.Source, j.URL, j.ApplyURL, j.DescriptionText)
	}
}

// Quitting the app during a fetch is not a fault of the source.
func TestBughuntR10BQuitIsNotASourceError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "x", Name: "X", ATS: model.ATSLever, Board: "x"}}); err != nil {
		t.Fatal(err)
	}
	c := New(st, sources.Registry{model.ATSLever: &sources.Lever{BaseURL: srv.URL}}, Options{Client: http.DefaultClient})
	go func() { <-started; cancel() }()
	_, _ = c.FetchCompanies(ctx, "x")
	l, err := st.SourceStatuses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if l[0].LastError != "" {
		t.Errorf("source error after quitting: %q", l[0].LastError)
	}
}
