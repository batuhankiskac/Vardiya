package sources

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const (
	secretCVFirstDetail  = "/mcdonald-s-turkey/maslak-1453-misafir-deneyim-lideri-is-ilanlari-1888946"
	secretCVSecondDetail = "/atasun-optik/optisyen-istanbul-anadolu-yakasi-is-ilanlari-1888964"
)

func serveRecorded(t *testing.T, w http.ResponseWriter, name string) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Errorf("fixture %s: %v", name, err)
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func TestSecretCVListAndDetail(t *testing.T) {
	var mu sync.Mutex
	var listReqs, detailReqs int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/is-ilanlari/staj-is-ilanlari":
			listReqs++
			serveRecorded(t, w, "secretcv_list.html")
		case secretCVFirstDetail:
			detailReqs++
			serveRecorded(t, w, "secretcv_detail.html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := &SecretCV{BaseURL: srv.URL, SiteURL: "https://www.secretcv.com", DetailLimit: 1}
	co := model.Company{
		Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV, Board: "feed",
		Queries: []string{"is-ilanlari/staj-is-ilanlari"}, Keywords: []string{"misafir"},
	}
	res := fetchFeed(t, s, co, nil)
	if listReqs != 1 || detailReqs != 1 {
		t.Fatalf("requests: list=%d detail=%d, want 1/1", listReqs, detailReqs)
	}
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.SourceID != "1888946" || j.Title != "Maslak 1453 - Misafir Deneyim Lideri" || j.Company != "McDonald's Turkey" {
		t.Errorf("first job fields: %+v", j)
	}
	if j.URL != "https://www.secretcv.com"+secretCVFirstDetail || j.LocationText != "İstanbul Avrupa / Sarıyer" {
		t.Errorf("url/location: %q / %q", j.URL, j.LocationText)
	}
	if !strings.Contains(j.DescriptionHTML, "Espresso") {
		t.Errorf("detail description not merged: %.80q", j.DescriptionHTML)
	}
	if j.PostedAt != "2026-12-18T21:00:03Z" || j.DeadlineAt != "2027-04-06T00:00:00Z" {
		t.Errorf("dates: posted=%q deadline=%q", j.PostedAt, j.DeadlineAt)
	}
	if j.EmploymentHint != model.EmploymentFullTime || j.CountryHint != "TR" {
		t.Errorf("hints: employment=%q country=%q", j.EmploymentHint, j.CountryHint)
	}
	wantStructured := map[string]bool{"posted_at": true, "deadline": true, "employment_type": true, "city": true, "country": true}
	for _, f := range j.Structured {
		delete(wantStructured, f)
	}
	if len(wantStructured) != 0 {
		t.Errorf("RawJob.Structured missing %v (got %v)", wantStructured, j.Structured)
	}
	second := res.Jobs[1]
	if second.SourceID != "1888964" || second.Title != "Optisyen- İstanbul (Anadolu Yakası)" || second.Company != "Atasun Optik" {
		t.Errorf("second job fields: %+v", second)
	}
	if second.DescriptionHTML != "" || second.PostedAt != "" {
		t.Errorf("non-matching card must not get a detail request: %+v", second)
	}

	// Known postings do not trigger detail requests again.
	res = fetchFeed(t, s, co, map[string]bool{"1888946": true, "1888964": true})
	if detailReqs != 1 {
		t.Errorf("known postings refreshed details: %d", detailReqs)
	}
	if len(res.Jobs) != 2 || res.Jobs[0].DescriptionHTML != "" {
		t.Errorf("known fetch changed result: %+v", res.Jobs)
	}
}

// New matching postings beyond DetailLimit must not be stored without their
// detail; they stay unknown and are detailed on the next run.
func TestSecretCVDetailCapProgress(t *testing.T) {
	detailReqs := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/is-ilanlari/staj-is-ilanlari":
			serveRecorded(t, w, "secretcv_list.html")
		case secretCVFirstDetail, secretCVSecondDetail:
			detailReqs[r.URL.Path]++
			serveRecorded(t, w, "secretcv_detail.html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := &SecretCV{BaseURL: srv.URL, SiteURL: "https://www.secretcv.com", DetailLimit: 1}
	co := model.Company{
		Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV, Board: "feed",
		Queries: []string{"is-ilanlari/staj-is-ilanlari"}, Keywords: []string{"misafir", "optisyen"},
	}
	res := fetchFeed(t, s, co, nil)
	if len(res.Jobs) != 1 || res.Jobs[0].SourceID != "1888946" || res.Jobs[0].DescriptionHTML == "" {
		t.Fatalf("first run must store only the detailed posting: %+v", res.Jobs)
	}
	if detailReqs[secretCVFirstDetail] != 1 || detailReqs[secretCVSecondDetail] != 0 {
		t.Fatalf("first run detail requests: %v", detailReqs)
	}
	res = fetchFeed(t, s, co, map[string]bool{"1888946": true})
	if len(res.Jobs) != 2 {
		t.Fatalf("second run jobs = %d, want known + next new", len(res.Jobs))
	}
	if res.Jobs[0].SourceID != "1888946" || res.Jobs[0].DescriptionHTML != "" {
		t.Errorf("known row refresh: %+v", res.Jobs[0])
	}
	if res.Jobs[1].SourceID != "1888964" || res.Jobs[1].DescriptionHTML == "" {
		t.Errorf("second new posting must get its detail next run: %+v", res.Jobs[1])
	}
	if detailReqs[secretCVSecondDetail] != 1 {
		t.Errorf("second detail requests = %v", detailReqs)
	}
	res = fetchFeed(t, s, co, map[string]bool{"1888946": true, "1888964": true})
	if len(res.Jobs) != 2 || detailReqs[secretCVFirstDetail] != 1 || detailReqs[secretCVSecondDetail] != 1 {
		t.Errorf("known-only run changed detail requests: %v", detailReqs)
	}
}

func TestISKURDetailCapProgress(t *testing.T) {
	detailGets := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodGet:
			serveRecorded(t, w, "iskur_form.html")
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodPost:
			serveRecorded(t, w, "iskur_search.html")
		case r.URL.Path == iskurDetailPath && r.Method == http.MethodGet:
			detailGets++
			serveRecorded(t, w, "iskur_detail.html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := &ISKUR{BaseURL: srv.URL, SiteURL: "https://esube.iskur.gov.tr", DetailLimit: 1}
	co := model.Company{
		Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed",
		Queries: []string{"yazılım"}, Keywords: []string{"yazılım", "bilgi işlem"},
	}
	res := fetchFeed(t, s, co, nil)
	if len(res.Jobs) != 1 || res.Jobs[0].SourceID != "00009942110" || res.Jobs[0].DescriptionHTML == "" {
		t.Fatalf("first run must store only the detailed row: %+v", res.Jobs)
	}
	if detailGets != 1 {
		t.Fatalf("first detail requests = %d, want 1", detailGets)
	}
	known := map[string]bool{res.Jobs[0].SourceID: true}
	res = fetchFeed(t, s, co, known)
	if len(res.Jobs) != 2 {
		t.Fatalf("second run jobs = %d, want known + next new", len(res.Jobs))
	}
	if res.Jobs[1].Title != "Yazılım Geliştirme/Bilgisayar Yazılım Teknisyeni" || res.Jobs[1].DescriptionHTML == "" {
		t.Errorf("next new row must get detail: %+v", res.Jobs[1])
	}
	if detailGets != 2 {
		t.Errorf("second detail requests = %d, want 2", detailGets)
	}
	known[res.Jobs[1].SourceID] = true
	res = fetchFeed(t, s, co, known)
	if len(res.Jobs) != 2 || detailGets != 2 {
		t.Errorf("known-only run jobs=%d detailGets=%d", len(res.Jobs), detailGets)
	}
}

func TestSecretCVPathGuard(t *testing.T) {
	good := map[string]string{
		"is-ilanlari":                         "is-ilanlari",
		"/is-ilanlari/staj-is-ilanlari":       "is-ilanlari/staj-is-ilanlari",
		"is-ilanlari/yeni-mezun-is-ilanlari/": "is-ilanlari/yeni-mezun-is-ilanlari",
	}
	for in, want := range good {
		got, ok := secretCVListPath(in)
		if !ok || got != want {
			t.Errorf("accepted %q -> %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "is-ilanlari/ara", "is-ilanlari/arama", "is-ilanlari/staj?sf=2", "is-ilanlari/staj-is-ilanlari?s=bilisim", "https://www.secretcv.com/is-ilanlari/staj-is-ilanlari", "../is-ilanlari", "is-ilanlari/ü"} {
		if got, ok := secretCVListPath(in); ok {
			t.Errorf("disallowed query %q accepted as %q", in, got)
		}
	}
}

func TestISKURSearchAndDetail(t *testing.T) {
	var mu sync.Mutex
	var formGets, posts, detailGets int
	var posted url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodGet:
			formGets++
			serveRecorded(t, w, "iskur_form.html")
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodPost:
			posts++
			_ = r.ParseForm()
			posted = r.PostForm
			serveRecorded(t, w, "iskur_search.html")
		case r.URL.Path == iskurDetailPath && r.Method == http.MethodGet:
			detailGets++
			serveRecorded(t, w, "iskur_detail.html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := &ISKUR{BaseURL: srv.URL, SiteURL: "https://esube.iskur.gov.tr", DetailLimit: 1}
	co := model.Company{
		Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed",
		Queries: []string{"yazılım"}, Keywords: []string{"yazılım", "bilgi işlem"},
	}
	res := fetchFeed(t, s, co, nil)
	if formGets != 1 || posts != 1 || detailGets != 1 {
		t.Fatalf("requests: form=%d post=%d detail=%d, want 1/1/1", formGets, posts, detailGets)
	}
	if posted.Get("__VIEWSTATE") != "test-viewstate" || posted.Get("__EVENTTARGET") != "ctl04$ctlAcikIsPageCommand$CommandItem_Search" {
		t.Errorf("ViewState/event not submitted: %v", posted)
	}
	if posted.Get("ctl04$ctlArananMetin2") != "yazılım" || posted.Get("ctl04$IsyeriTuruRadios") != "ozelSektorRadio" {
		t.Errorf("search form values missing: %v", posted)
	}
	if _, ok := posted["ctl04$ctlEngelli"]; ok {
		t.Error("unchecked checkbox was submitted")
	}
	if len(res.Jobs) != 1 {
		t.Fatalf("jobs = %d, want 1 (DetailLimit 1; second matching row waits for next run)", len(res.Jobs))
	}
	j := res.Jobs[0]
	if j.SourceID != "00009942110" || j.Title != "Bilgi İşlem Destek Sorumlusu" || j.Company != "İŞKUR" {
		t.Errorf("first row: %+v", j)
	}
	if j.LocationText != "TRABZON / ORTAHİSAR" || j.CityHint != "TRABZON" || j.CountryHint != "TR" {
		t.Errorf("location: %+v", j)
	}
	if j.EmploymentHint != model.EmploymentFullTime || j.DeadlineAt != "2027-01-15T20:59:00Z" {
		t.Errorf("employment/deadline: %q %q", j.EmploymentHint, j.DeadlineAt)
	}
	if !strings.HasPrefix(j.URL, "https://esube.iskur.gov.tr"+iskurDetailPath+"?uiID=") {
		t.Errorf("url = %q", j.URL)
	}
	if !strings.Contains(j.DescriptionHTML, "Şirketimizin merkez") {
		t.Errorf("detail description missing: %.80q", j.DescriptionHTML)
	}
	// Known postings do not trigger detail requests again.
	known := map[string]bool{"00009942110": true, "00009941763": true}
	res = fetchFeed(t, s, co, known)
	if len(res.Jobs) != 2 {
		t.Errorf("known listing refresh jobs = %d, want 2", len(res.Jobs))
	}
	if detailGets != 1 {
		t.Errorf("known postings refreshed details: %d", detailGets)
	}
}

func TestISKURDetailFailureKeepsListing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodGet:
			serveRecorded(t, w, "iskur_form.html")
		case r.URL.Path == iskurSearchPath && r.Method == http.MethodPost:
			serveRecorded(t, w, "iskur_search.html")
		case r.URL.Path == iskurDetailPath:
			http.Error(w, "temporary failure", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := &ISKUR{BaseURL: srv.URL, DetailLimit: 5}
	co := model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed", Queries: []string{"yazılım"}}
	res := fetchFeed(t, s, co, nil)
	if len(res.Jobs) != 2 || res.Jobs[0].DescriptionHTML != "" {
		t.Errorf("detail failure must keep listing rows: %+v", res.Jobs)
	}
}

func TestTurkishPlatformKindsAndRegistry(t *testing.T) {
	reg := DefaultRegistry()
	for _, ats := range []model.ATS{model.ATSSecretCV, model.ATSISKUR} {
		if ats.Kind() != model.KindPlatform || !ats.IsFeed() {
			t.Errorf("%s kind=%q feed=%v, want platform/feed", ats, ats.Kind(), ats.IsFeed())
		}
		if _, ok := reg[ats]; !ok {
			t.Errorf("no default adapter for %s", ats)
		}
	}
}

func TestISKURHelpers(t *testing.T) {
	loc, city := iskurLocation("İl Geneli Başvuru  (TRABZON / ORTAHİSAR) ")
	if loc != "TRABZON / ORTAHİSAR" || city != "TRABZON" {
		t.Errorf("location = %q / %q", loc, city)
	}
	if got := parseDotDateTRT("15.01.2027"); got != "2027-01-15T20:59:00Z" {
		t.Errorf("deadline = %q", got)
	}
	if got := parseDotDateTRT("bozuk"); got != "" {
		t.Errorf("garbage deadline = %q", got)
	}
	if got := turkishEmploymentHint("Tam Zamanlı, Engelli"); got != model.EmploymentFullTime {
		t.Errorf("employment = %q", got)
	}
	if got := turkishEmploymentHint("Stajyer"); got != model.EmploymentInternship {
		t.Errorf("internship = %q", got)
	}
}
