package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Fixtures in testdata/ are trimmed recordings of the live endpoints taken on
// 2026-12-16 (workable_yodeck.json was recorded on 2026-12-17, after Workable
// answered 429 to every request on the 16th; two jobs, descriptions truncated).

// fixtureServer serves path -> fixture file; anything else is 404. It also
// records requests so tests can assert on query strings and headers.
func fixtureServer(t *testing.T, routes map[string]string) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	var seen []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r)
		file, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		b, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Errorf("fixture %s: %v", file, err)
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"v1"`)
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func fetch(t *testing.T, s Source, board string) Result {
	t.Helper()
	res, err := s.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Slug: board, Name: board, ATS: s.ATS(), Board: board}})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	return res
}

func TestGreenhouse(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/v1/boards/rollic/jobs": "greenhouse_rollic.json"})
	res := fetch(t, &Greenhouse{BaseURL: srv.URL}, "rollic")
	if got := (*seen)[0].URL.Query().Get("content"); got != "true" {
		t.Errorf("content param = %q", got)
	}
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.SourceID != "6234861004" || j.Title != "2D Artist, Action RPG" || j.LocationText != "Istanbul, Turkey" {
		t.Errorf("unexpected job: %+v", j)
	}
	if j.URL != "https://job-boards.greenhouse.io/rollic/jobs/6234861004" {
		t.Errorf("url = %q", j.URL)
	}
	if !strings.HasPrefix(j.DescriptionHTML, "<div") {
		t.Errorf("content must be unescaped HTML, got %.40q", j.DescriptionHTML)
	}
	if j.PostedAt != "2026-12-15T08:42:00Z" {
		t.Errorf("posted = %q", j.PostedAt)
	}
	if j.EmploymentHint != model.EmploymentFullTime {
		t.Errorf("employment hint = %q (metadata Time Type)", j.EmploymentHint)
	}
	if res.ETag != `"v1"` {
		t.Errorf("etag = %q", res.ETag)
	}
}

func TestGreenhouseNotModifiedAndNotFound(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/v1/boards/rollic/jobs": "greenhouse_rollic.json"})
	g := &Greenhouse{BaseURL: srv.URL}
	res, err := g.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "rollic"}, ETag: `"v1"`})
	if err != nil || !res.NotModified || len(res.Jobs) != 0 {
		t.Fatalf("want 304 handling, got %+v, %v", res, err)
	}
	_, err = g.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "nope"}})
	if !errors.Is(err, ErrBoardNotFound) {
		t.Fatalf("want ErrBoardNotFound, got %v", err)
	}
}

func TestLever(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/v0/postings/dreamgames": "lever_dreamgames.json"})
	res := fetch(t, &Lever{BaseURL: srv.URL}, "dreamgames")
	if got := (*seen)[0].URL.Query().Get("mode"); got != "json" {
		t.Errorf("mode = %q", got)
	}
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[1]
	if j.Title != "Product Specialist (New Grad)" || j.LocationText != "Istanbul" || j.CountryHint != "TR" {
		t.Errorf("unexpected: %+v", j)
	}
	if j.RemoteHint != model.RemoteOnsite || j.EmploymentHint != model.EmploymentFullTime {
		t.Errorf("hints: remote=%q employment=%q", j.RemoteHint, j.EmploymentHint)
	}
	if !strings.HasSuffix(j.ApplyURL, "/apply") || !strings.HasPrefix(j.URL, "https://jobs.lever.co/dreamgames/") {
		t.Errorf("urls: %q %q", j.URL, j.ApplyURL)
	}
	if j.PostedAt != "2022-03-14T19:34:20Z" {
		t.Errorf("posted = %q", j.PostedAt)
	}
	if !strings.Contains(res.Jobs[0].DescriptionHTML, "<h3>Responsibilities</h3>") {
		t.Errorf("lists should be folded into the description")
	}
}

func TestLeverEURegion(t *testing.T) {
	eu, _ := fixtureServer(t, map[string]string{"/v0/postings/dreamgames": "lever_dreamgames.json"})
	l := &Lever{BaseURL: "http://127.0.0.1:1", EUBaseURL: eu.URL}
	res, err := l.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "dreamgames", Region: "eu"}})
	if err != nil || len(res.Jobs) != 2 {
		t.Fatalf("eu region: %v %d", err, len(res.Jobs))
	}
}

func TestAshby(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/posting-api/job-board/agavegames": "ashby_agavegames.json"})
	res := fetch(t, &Ashby{BaseURL: srv.URL}, "agavegames")
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[1]
	if j.Title != "Growth Specialist (New Grad)" || j.CityHint != "İstanbul" || j.CountryHint != "Turkey" {
		t.Errorf("unexpected: %+v", j)
	}
	if j.RemoteHint != model.RemoteOnsite || j.EmploymentHint != model.EmploymentFullTime {
		t.Errorf("hints: %q %q", j.RemoteHint, j.EmploymentHint)
	}
	if j.PostedAt != "2026-04-28T15:52:59Z" || j.ApplyURL == "" || j.DescriptionHTML == "" {
		t.Errorf("fields: posted=%q apply=%q desc=%d", j.PostedAt, j.ApplyURL, len(j.DescriptionHTML))
	}
}

func TestWorkable(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/api/v1/widget/accounts/yodeck": "workable_yodeck.json"})
	res := fetch(t, &Workable{BaseURL: srv.URL}, "yodeck")
	if got := (*seen)[0].URL.Query().Get("details"); got != "true" {
		t.Errorf("details = %q", got)
	}
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	fs, rem := res.Jobs[0], res.Jobs[1]
	if fs.EmploymentHint != model.EmploymentFullTime || fs.CountryHint != "Greece" || fs.LocationText != "Athens, Greece" {
		t.Errorf("full stack: %+v", fs)
	}
	if fs.PostedAt != "2026-12-14T00:00:00Z" || fs.SourceID != "372BD790AB" || fs.URL != "https://apply.workable.com/j/372BD790AB" {
		t.Errorf("full stack fields: %q %q %q", fs.PostedAt, fs.SourceID, fs.URL)
	}
	if rem.RemoteHint != model.RemoteRemote || !strings.Contains(rem.LocationText, "Remote") {
		t.Errorf("remote job: %+v", rem)
	}
}

func TestSmartRecruiters(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{
		"/v1/companies/DeliveryHero/postings":                 "smartrecruiters_list.json",
		"/v1/companies/DeliveryHero/postings/744000167091689": "smartrecruiters_detail.json",
	})
	s := &SmartRecruiters{BaseURL: srv.URL}
	res, err := s.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "DeliveryHero", Countries: []string{"TR"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].URL.Query().Get("country"); got != "tr" {
		t.Errorf("country param = %q", got)
	}
	if len(res.Jobs) != 1 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.Title != "Talent Acquisition Manager" || j.CityHint != "İstanbul" || j.CountryHint != "tr" || j.LocationText != "İstanbul, Türkiye" {
		t.Errorf("unexpected: %+v", j)
	}
	if !strings.HasPrefix(j.URL, "https://jobs.smartrecruiters.com/DeliveryHero/744000167091689") || !strings.Contains(j.DescriptionHTML, "Job Description") {
		t.Errorf("detail not merged: url=%q", j.URL)
	}
}

func TestSmartRecruitersCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"totalFound": 5000, "content": []}`))
	}))
	defer srv.Close()
	_, err := (&SmartRecruiters{BaseURL: srv.URL}).Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "Big"}})
	if err == nil {
		t.Fatal("a board over the cap must fail rather than return a partial listing")
	}
}

func TestRecruitee(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/obilet/api/offers/": "recruitee_obilet.json"})
	// Production pattern is https://%s.recruitee.com; tests put the board in the path.
	res := fetch(t, &Recruitee{BaseURLPattern: srv.URL + "/%s"}, "obilet")
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	ai, idari := res.Jobs[0], res.Jobs[1]
	if ai.RemoteHint != model.RemoteRemote || ai.LocationText != "Istanbul · Remote job" || ai.CountryHint != "TR" {
		t.Errorf("remote offer: %+v", ai)
	}
	if idari.Title != "İdari İşler Müdürü" || idari.RemoteHint != model.RemoteOnsite {
		t.Errorf("onsite offer: %+v", idari)
	}
	if ai.PostedAt != "2026-11-27T12:13:36Z" || ai.EmploymentHint != model.EmploymentFullTime {
		t.Errorf("fields: %q %q", ai.PostedAt, ai.EmploymentHint)
	}
}

func TestEmploymentFromLabel(t *testing.T) {
	cases := map[string]model.EmploymentType{
		"Full-time": model.EmploymentFullTime, "FullTime": model.EmploymentFullTime, "Intern": model.EmploymentInternship,
		"Part-time": model.EmploymentPartTime, "Contract": model.EmploymentContract, "Temporary": model.EmploymentContract,
		"": model.EmploymentUnknown, "Software Engineering": model.EmploymentUnknown,
	}
	for in, want := range cases {
		if got := employmentFromLabel(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
