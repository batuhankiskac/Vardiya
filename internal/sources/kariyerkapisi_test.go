package sources

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// kkServer serves the recorded Kariyer Kapısı API answers (captured
// 2026-12-19) and counts requests per path.
func kkServer(t *testing.T) (*httptest.Server, map[string]int, *[]string) {
	t.Helper()
	hits := map[string]int{}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "want JSON POST", http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		hits[r.URL.Path]++
		switch r.URL.Path {
		case "/api" + kkListPath:
			serveRecorded(t, w, "kariyerkapisi_list.json")
		case "/api" + kkSearchPath:
			var page struct {
				SearchIlan json.RawMessage `json:"searchIlan"`
			}
			raw, _ := os.ReadFile("testdata/kariyerkapisi_list.json")
			_ = json.Unmarshal(raw, &page)
			_, _ = w.Write(page.SearchIlan)
		case "/api" + kkDetailPath:
			serveRecorded(t, w, "kariyerkapisi_detail.json")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, hits, &bodies
}

func kkCompany() model.Company {
	return model.Company{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi, Board: "feed"}
}

func TestKariyerKapisiListAndDetail(t *testing.T) {
	srv, hits, _ := kkServer(t)
	s := &KariyerKapisi{APIURL: srv.URL + "/api", SiteURL: "https://kariyerkapisi.gov.tr", DetailLimit: 5}
	res := fetchFeed(t, s, kkCompany(), nil)
	if len(res.Jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.SourceID != "43ffacf3-c573-4469-8108-08b63a69ae6d" ||
		j.URL != "https://kariyerkapisi.gov.tr/IlanDetay?i=43ffacf3-c573-4469-8108-08b63a69ae6d" || j.ApplyURL != j.URL {
		t.Errorf("ids/urls: %+v", j)
	}
	if j.Company != "TARIM VE ORMAN BAKANLIĞI" || j.Department != "PERSONEL GENEL MÜDÜRLÜĞÜ" {
		t.Errorf("employer: %q / %q", j.Company, j.Department)
	}
	if j.Title != "128 SÖZLEŞMELİ PERSONEL ALIM İLANI" {
		t.Errorf("title prefix not stripped: %q", j.Title)
	}
	// 2026-12-20T23:59:00 Turkey time = 20:59 UTC.
	if j.DeadlineAt != "2026-12-20T20:59:00Z" || j.PostedAt != "2026-12-13T21:01:00Z" {
		t.Errorf("dates: posted %q deadline %q", j.PostedAt, j.DeadlineAt)
	}
	if j.EmploymentHint != model.EmploymentContract || j.CountryHint != "TR" {
		t.Errorf("hints: %q %q", j.EmploymentHint, j.CountryHint)
	}
	if strings.Contains(j.DescriptionHTML, "Son başvuru") || // it has its own field, see kkSummaryHTML
		!strings.Contains(j.DescriptionHTML, "657 sayılı Devlet Memurları Kanunu") ||
		strings.Contains(j.DescriptionHTML, "[justify]") || strings.Contains(j.DescriptionHTML, "[size") {
		t.Errorf("description: %s", j.DescriptionHTML)
	}
	// The repeated "KURUM - KURUM - " prefix is stripped too.
	ext := res.Jobs[2]
	if ext.Title != "SÖZLEŞMELİ PERSONEL ALIMI" {
		t.Errorf("double prefix: %q", ext.Title)
	}
	// External-application posting: apply link goes out, no detail request.
	if !strings.HasPrefix(ext.ApplyURL, "https://ais.osym.gov.tr") || !strings.HasPrefix(ext.URL, "https://kariyerkapisi.gov.tr/IlanDetay?i=") {
		t.Errorf("external apply: %+v", ext)
	}
	if ext.FilterText != "Merkezi Yerleştirme (ÖSYM)" {
		t.Errorf("trailing comma not trimmed: %q", ext.FilterText)
	}
	if hits["/api"+kkListPath] != 1 || hits["/api"+kkDetailPath] != 2 {
		t.Errorf("requests: %v", hits)
	}
}

func TestKariyerKapisiDetailCapAndKnown(t *testing.T) {
	srv, hits, _ := kkServer(t)
	s := &KariyerKapisi{APIURL: srv.URL + "/api", SiteURL: "https://kariyerkapisi.gov.tr", DetailLimit: 1}
	res := fetchFeed(t, s, kkCompany(), nil)
	// Second on-portal posting is beyond the cap: left out for a later run.
	// The external posting needs no detail and is always kept.
	if len(res.Jobs) != 2 || res.Jobs[0].SourceID != "43ffacf3-c573-4469-8108-08b63a69ae6d" || res.Jobs[1].SourceID != "05df4018-1e84-446c-a0b1-df574f8647f1" {
		t.Fatalf("first run: %+v", res.Jobs)
	}
	if hits["/api"+kkDetailPath] != 1 {
		t.Fatalf("detail requests = %d", hits["/api"+kkDetailPath])
	}
	known := map[string]bool{"43ffacf3-c573-4469-8108-08b63a69ae6d": true, "05df4018-1e84-446c-a0b1-df574f8647f1": true}
	res = fetchFeed(t, s, kkCompany(), known)
	if len(res.Jobs) != 3 || hits["/api"+kkDetailPath] != 2 {
		t.Fatalf("second run jobs=%d details=%d", len(res.Jobs), hits["/api"+kkDetailPath])
	}
	known["f175acc7-8a3a-4916-8ecf-d26c5189ebe1"] = true
	_ = fetchFeed(t, s, kkCompany(), known)
	if hits["/api"+kkDetailPath] != 2 {
		t.Errorf("known-only run fetched details: %v", hits)
	}
}

func TestKariyerKapisiQueriesUseSearch(t *testing.T) {
	srv, hits, bodies := kkServer(t)
	s := &KariyerKapisi{APIURL: srv.URL + "/api", DetailLimit: 1}
	co := kkCompany()
	co.Queries = []string{"hemşire", " "}
	res := fetchFeed(t, s, co, map[string]bool{"43ffacf3-c573-4469-8108-08b63a69ae6d": true, "f175acc7-8a3a-4916-8ecf-d26c5189ebe1": true})
	if len(res.Jobs) != 3 || hits["/api"+kkSearchPath] != 1 || hits["/api"+kkListPath] != 0 {
		t.Fatalf("jobs=%d hits=%v", len(res.Jobs), hits)
	}
	if !strings.Contains((*bodies)[0], `"searchText":"hemşire"`) {
		t.Errorf("search body: %s", (*bodies)[0])
	}
}

func TestKariyerKapisiChangedShapeFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()
	s := &KariyerKapisi{APIURL: srv.URL}
	if _, err := s.Fetch(t.Context(), http.DefaultClient, Request{Company: kkCompany()}); err == nil {
		t.Error("missing searchIlan must be an error, not an empty listing")
	}
}

func TestBBCodeToHTML(t *testing.T) {
	got := bbcodeToHTML("[justify][size=14pt][b]Şartlar[/b] <x>\n\n\n\n1) A[/size][/justify]")
	want := "<div><b>Şartlar</b> &lt;x&gt;<br><br>1) A</div>"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if bbcodeToHTML("  ") != "" {
		t.Error("blank must stay empty")
	}
}
