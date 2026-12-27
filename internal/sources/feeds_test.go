package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Fixtures are trimmed recordings of the live feeds taken on 2026-12-16.

func feedCompany(ats model.ATS, queries ...string) model.Company {
	return model.Company{Slug: string(ats), Name: string(ats), ATS: ats, Board: "feed", Queries: queries}
}

func fetchFeed(t *testing.T, s Source, co model.Company, known map[string]bool) Result {
	t.Helper()
	res, err := s.Fetch(context.Background(), http.DefaultClient, Request{Company: co, Known: known})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	return res
}

func TestRemotive(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/api/remote-jobs": "remotive_software.json"})
	res := fetchFeed(t, &Remotive{BaseURL: srv.URL}, feedCompany(model.ATSRemotive, "software-dev", "data"), nil)
	if len(*seen) != 2 || (*seen)[0].URL.Query().Get("category") != "software-dev" || (*seen)[1].URL.Query().Get("category") != "data" {
		t.Fatalf("requests: %v", *seen)
	}
	if len(res.Jobs) != 3 { // same fixture twice, deduplicated by id
		t.Fatalf("jobs = %d, want 3", len(res.Jobs))
	}
	j := res.Jobs[0]
	if !strings.HasPrefix(j.URL, "https://remotive.com/remote-jobs/") || j.Company == "" || j.RemoteHint != model.RemoteRemote || j.PostedAt == "" {
		t.Errorf("unexpected job: %+v", j)
	}
	if !strings.Contains(j.FilterText, "javascript") && j.FilterText == "" {
		t.Errorf("tags missing from FilterText: %q", j.FilterText)
	}
}

func TestRemoteOKSkipsLegalNotice(t *testing.T) {
	srv, _ := fixtureServer(t, map[string]string{"/api": "remoteok_api.json"})
	res := fetchFeed(t, &RemoteOK{BaseURL: srv.URL}, feedCompany(model.ATSRemoteOK), nil)
	if len(res.Jobs) != 4 {
		t.Fatalf("jobs = %d, want 4 (legal notice skipped)", len(res.Jobs))
	}
	j := res.Jobs[0]
	if !strings.HasPrefix(strings.ToLower(j.URL), "https://remoteok.com/remote-jobs/") || j.Company != "Reign" || j.Title != "Staff Engineer AI Native Commerce" {
		t.Errorf("unexpected job: %+v", j)
	}
	if j.SourceID != "1139015" || j.PostedAt != "2026-12-15T16:00:22Z" || j.RemoteHint != model.RemoteRemote {
		t.Errorf("unexpected fields: %+v", j)
	}
}

func TestArbeitnow(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/api/job-board-api": "arbeitnow_page1.json"})
	res := fetchFeed(t, &Arbeitnow{BaseURL: srv.URL, MaxPages: 2}, feedCompany(model.ATSArbeitnow), nil)
	if len(*seen) != 2 { // the fixture names a next page; its size says nothing
		t.Fatalf("requests = %d", len(*seen))
	}
	if len(res.Jobs) != 4 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[0]
	if strings.Contains(j.DescriptionHTML, "&lt;") || !strings.Contains(j.DescriptionHTML, "<p>") {
		t.Errorf("description must be unescaped HTML: %.60q", j.DescriptionHTML)
	}
	if j.Company == "" || !strings.HasPrefix(j.URL, "https://www.arbeitnow.com/") || j.PostedAt == "" {
		t.Errorf("unexpected job: %+v", j)
	}
}

func TestHimalayas(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{"/jobs/api/search": "himalayas_search.json"})
	res := fetchFeed(t, &Himalayas{BaseURL: srv.URL, MaxPages: 2}, feedCompany(model.ATSHimalayas, "software intern"), nil)
	if (*seen)[0].URL.Query().Get("q") != "software intern" {
		t.Errorf("query = %v", (*seen)[0].URL.RawQuery)
	}
	if len(res.Jobs) != 3 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.RemoteHint != model.RemoteRemote || !strings.HasPrefix(j.URL, "https://himalayas.app/") || j.PostedAt == "" || j.Company == "" {
		t.Errorf("unexpected job: %+v", j)
	}
}

func TestWeWorkRemotely(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/categories/remote-programming-jobs.rss" {
			http.NotFound(w, r)
			return
		}
		b, _ := os.ReadFile("testdata/wwr_programming.rss")
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write(b)
	}))
	defer srv.Close()
	res := fetchFeed(t, &WeWorkRemotely{BaseURL: srv.URL}, feedCompany(model.ATSWeWorkRemotely, "remote-programming-jobs"), nil)
	if len(res.Jobs) != 3 {
		t.Fatalf("jobs = %d", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.Company != "Lemon.io" || j.Title != "Senior React Full-stack Developer" {
		t.Errorf("title/company split: %q / %q", j.Company, j.Title)
	}
	if j.URL != "https://weworkremotely.com/remote-jobs/lemon-io-senior-react-full-stack-developer-8" || strings.Contains(j.URL, "utm_") {
		t.Errorf("url = %q", j.URL)
	}
	if j.PostedAt != "2026-11-19T16:12:15Z" || !strings.Contains(j.DescriptionHTML, "<p>") {
		t.Errorf("posted/description: %q %.40q", j.PostedAt, j.DescriptionHTML)
	}
}

func TestHackerNewsThread(t *testing.T) {
	srv, seen := fixtureServer(t, map[string]string{
		"/api/v1/search_by_date": "hn_search.json",
		"/api/v1/items/50716606": "hn_thread.json",
	})
	res := fetchFeed(t, &HackerNews{BaseURL: srv.URL}, feedCompany(model.ATSHackerNews), nil)
	if len(*seen) != 2 {
		t.Fatalf("requests = %d, want search + thread", len(*seen))
	}
	if len(res.Jobs) != 8 { // the pipe-less comment is skipped
		t.Fatalf("jobs = %d, want 8", len(res.Jobs))
	}
	byCompany := map[string]RawJob{}
	for _, j := range res.Jobs {
		byCompany[j.Company] = j
	}
	tasig := byCompany["Tasig"]
	if tasig.Title != "Founding engineer, as an owner" || tasig.RemoteHint != model.RemoteRemote || tasig.URL != "https://news.ycombinator.com/item?id=50716612" {
		t.Errorf("tasig: %+v", tasig)
	}
	qc := byCompany["Qualcomm"]
	if qc.Title != "Engineer" || qc.RemoteHint != model.RemoteRemote || !strings.Contains(qc.FilterText, "entry-level") {
		t.Errorf("qualcomm: %+v", qc)
	}
	ws := byCompany["WireScreen (Series A)"]
	if !strings.Contains(ws.Title, "Senior Software Engineer") || ws.RemoteHint != model.RemoteHybrid {
		t.Errorf("wirescreen: %+v", ws)
	}
	sh := byCompany["Shepherd (Series B)"]
	if sh.RemoteHint != model.RemoteOnsite || !strings.Contains(sh.LocationText, "San Francisco") || sh.Title == "ONSITE" {
		t.Errorf("shepherd: %+v", sh)
	}
}

func TestParseHNCommentIntern(t *testing.T) {
	j, ok := ParseHNComment(hnItem{ID: 7, Text: "Acme | Software Engineering Intern | Berlin | ONSITE<p>Summer internship for students.", CreatedAt: "2026-12-02T10:00:00Z"})
	if !ok || j.EmploymentHint != model.EmploymentInternship || j.Title != "Software Engineering Intern" || j.LocationText != "Berlin · ONSITE" {
		t.Errorf("%+v ok=%v", j, ok)
	}
	j, ok = ParseHNComment(hnItem{ID: 9, Text: "SwingVision | Berkeley, CA | Full Time | Mobile Engineer<p>x"})
	if !ok || j.Title != "Mobile Engineer" || j.LocationText != "Berkeley, CA" {
		t.Errorf("city/state place: %+v", j)
	}
	if _, ok := ParseHNComment(hnItem{ID: 8, Text: ""}); ok {
		t.Error("empty (deleted) comment must be skipped")
	}
}

func TestKariyerSearchAndDetail(t *testing.T) {
	var searches, details int
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search" && r.Method == "POST":
			searches++
			b := make([]byte, 400)
			n, _ := r.Body.Read(b)
			lastBody = string(b[:n])
			http.ServeFile(w, r, "testdata/kariyer_search.json")
		case r.URL.Path == "/job" && r.Method == "GET":
			details++
			http.ServeFile(w, r, "testdata/kariyer_detail.json")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	k := &Kariyer{BaseURL: srv.URL, SiteURL: "https://www.kariyer.net", PageSize: 10, DetailLimit: 5}
	co := feedCompany(model.ATSKariyer, "stajyer yazılım", "yazılım stajı")
	co.Keywords = []string{"yazılım"}
	res := fetchFeed(t, k, co, nil)
	if searches != 2 || !strings.Contains(lastBody, `"keyword":"yazılım stajı"`) || !strings.Contains(lastBody, `"size":10`) {
		t.Errorf("searches=%d body=%s", searches, lastBody)
	}
	if len(res.Jobs) != 3 {
		t.Fatalf("jobs = %d, want 3 (deduplicated across queries)", len(res.Jobs))
	}
	if details != 1 { // only the title matching the keyword filter gets a detail request
		t.Errorf("detail requests = %d, want 1", details)
	}
	var test RawJob
	for _, j := range res.Jobs {
		if j.SourceID == "4615045" {
			test = j
		}
	}
	if test.URL != "https://www.kariyer.net/is-ilani/ng-arastirma-internet-hizmetleri-yazilim-test-sorumlusu-yari-zamanli-uzaktan-4615045" {
		t.Errorf("url = %q", test.URL)
	}
	if test.RemoteHint != model.RemoteRemote || test.EmploymentHint != model.EmploymentPartTime || test.CountryHint != "Türkiye" {
		t.Errorf("hints: %+v", test)
	}
	if test.PostedAt != "2026-12-14T23:49:00Z" { // showTime 2026-12-15T02:49 in UTC+3
		t.Errorf("posted = %q", test.PostedAt)
	}
	if test.DescriptionHTML == "" || test.DeadlineAt != "2026-12-30T20:59:00Z" {
		t.Errorf("detail not applied: desc=%d deadline=%q", len(test.DescriptionHTML), test.DeadlineAt)
	}

	// Known postings do not trigger detail requests again.
	details = 0
	fetchFeed(t, k, co, map[string]bool{"4615045": true, "4610004": true, "4493869": true})
	if details != 0 {
		t.Errorf("known postings fetched details: %d", details)
	}
}

func TestMatchKeywords(t *testing.T) {
	cases := []struct {
		kw   []string
		text string
		want bool
	}{
		{nil, "anything", true},
		{[]string{"intern"}, "Software Engineering Internship", true},
		{[]string{"intern"}, "Internal Tools Lead", false},
		{[]string{"ai"}, "Airline Pilot", false},
		{[]string{"ai"}, "ML / AI Engineer", true},
		{[]string{"yazılım"}, "YAZILIM Geliştirici", true},
		{[]string{"full stack"}, "Full-Stack Developer", false},
		{[]string{"go"}, "Go Developer", true},
		{[]string{"go"}, "Gopher Wrangler", false},
	}
	for _, c := range cases {
		if got := MatchKeywords(c.kw, c.text); got != c.want {
			t.Errorf("MatchKeywords(%v, %q) = %v, want %v", c.kw, c.text, got, c.want)
		}
	}
}

func TestParseTurkishDate(t *testing.T) {
	if got := parseTurkishDate("30 Aralık 2026"); got != "2026-12-30T20:59:00Z" {
		t.Errorf("got %q", got)
	}
	if parseTurkishDate("yakında") != "" || parseTurkishDate("") != "" {
		t.Error("garbage must yield an empty date")
	}
}
