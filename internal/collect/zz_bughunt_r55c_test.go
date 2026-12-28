// file: internal/collect/zz_bughunt_r55c_test.go
package collect

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r55cRig struct {
	t   *testing.T
	st  *store.Store
	c   *Collector
	now time.Time
	co  model.Company
}

// r55c is one source on a fresh database with a clock of its own.
func r55c(t *testing.T, co model.Company, src sources.Source) *r55cRig {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SyncCompanies(context.Background(), []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	r := &r55cRig{t: t, st: st, now: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC), co: co}
	r.c = New(st, sources.Registry{co.ATS: src}, Options{Client: http.DefaultClient, Now: func() time.Time { return r.now }})
	return r
}

func (r *r55cRig) fetch() {
	r.t.Helper()
	p, err := r.c.FetchCompanies(context.Background(), r.co.Slug)
	if err != nil || p.Failed > 0 {
		r.t.Fatalf("fetch: %v %+v", err, p)
	}
}

// job is the only stored job and what the hard deadline filter says about it.
func (r *r55cRig) job() (j model.Job, out bool) {
	r.t.Helper()
	var id int64
	if err := r.st.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id); err != nil {
		r.t.Fatal(err)
	}
	j, err := r.st.GetJob(context.Background(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return j, !match.HardFilters(&profile.Profile{}, j, r.now).Passed
}

func r55cSite(t *testing.T, h http.HandlerFunc) string {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

// An employer extends a posting: it is still in the listing of the platform
// after the deadline that was read once, so that deadline is out of date.
func TestR55CPlatformDeadlineIsReadAgainWhenItHasPassed(t *testing.T) {
	closing := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	details := 0
	months := []string{"Ocak", "Şubat"}
	kariyer := r55cSite(t, func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/search" {
			io.WriteString(w, `{"data":{"jobs":{"items":[{"id":1,"title":"Muhasebe Uzmanı","companyName":"Örnek AŞ","jobUrl":"/is-ilani/x-1","allLocations":"Ankara","workType":"FullTime"}]}}}`)
			return
		}
		details++
		fmt.Fprintf(w, `{"data":{"jobGeneralInformation":{"qualificationsWithHtml":"<p>Ön muhasebe bilgisi</p>","closingDate":"%d %s %d"}}}`, closing.Day(), months[closing.Month()-1], closing.Year())
	})
	secret := r55cSite(t, func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/is-ilanlari" {
			io.WriteString(w, `<div class="cv-job-box"><a data-job-detail-link href="/ornek/muhasebe-uzmani-is-ilanlari-1">Muhasebe Uzmanı</a><a class="company">Örnek AŞ</a><span class="city"><span>Ankara</span></span></div>`)
			return
		}
		details++
		fmt.Fprintf(w, `<script type="application/ld+json">{"@type":"JobPosting","title":"Muhasebe Uzmanı","description":"Ön muhasebe bilgisi","validThrough":"%s"}</script>`, closing.Format("2006-01-02"))
	})
	for _, c := range []struct {
		name string
		co   model.Company
		src  sources.Source
	}{
		{"Kariyer.net", model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer, Board: "kariyer"}, &sources.Kariyer{BaseURL: kariyer, SiteURL: kariyer, PageSize: 25, DetailLimit: 20}},
		{"SecretCV", model.Company{Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV, Board: "secretcv"}, &sources.SecretCV{BaseURL: secret, SiteURL: secret, DetailLimit: 10}},
	} {
		t.Run(c.name, func(t *testing.T) {
			closing, details = time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC), 0
			r := r55c(t, c.co, c.src)
			r.fetch()
			if j, out := r.job(); !strings.HasPrefix(j.DeadlineAt, "2027-01-10") || out {
				t.Fatalf("control: first fetch: deadline %q, filtered out %v", j.DeadlineAt, out)
			}
			r.now = r.now.AddDate(0, 0, 1)
			r.fetch()
			if details != 1 {
				t.Fatalf("control: a posting that is still open is not read again: %d detail requests", details)
			}
			closing = time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC) // extended by the employer
			r.now = time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC)
			r.fetch()
			j, out := r.job()
			if j.Closed {
				t.Fatal("control: the posting is in the listing, so the job is open")
			}
			if !strings.HasPrefix(j.DeadlineAt, "2027-02-10") {
				t.Errorf("extended to 2027-02-10 and still listed: deadline %q", j.DeadlineAt)
			}
			if out {
				t.Error("an open posting is filtered out as expired")
			}
		})
	}
}

// A company board that takes the deadline off a posting, which stays online.
func TestR55CBoardTakesTheDeadlineOff(t *testing.T) {
	deadline := `"2027-01-10T23:59:00Z"`
	url := r55cSite(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"jobs":[{"id":1,"title":"Accountant","absolute_url":"https://x.example/1","location":{"name":"London, UK"},"content":"Books.","application_deadline":%s}]}`, deadline)
	})
	r := r55c(t, model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acme"}, &sources.Greenhouse{BaseURL: url})
	r.fetch()
	if j, out := r.job(); !strings.HasPrefix(j.DeadlineAt, "2027-01-10") || out {
		t.Fatalf("control: %q %v", j.DeadlineAt, out)
	}
	deadline = `"2027-01-20T23:59:00Z"`
	r.fetch()
	if j, _ := r.job(); !strings.HasPrefix(j.DeadlineAt, "2027-01-20") {
		t.Fatalf("control: a moved deadline is followed: %q", j.DeadlineAt)
	}
	deadline = "null"
	r.now = time.Date(2027, 1, 25, 9, 0, 0, 0, time.UTC)
	r.fetch()
	j, out := r.job()
	if j.Closed {
		t.Fatal("control: the job is open")
	}
	if out {
		t.Errorf("online without a deadline, but filtered out by the old one (%q)", j.DeadlineAt)
	}
}

// Lever: half a month's or two weeks' pay is no monthly or weekly pay.
func TestR55CLeverPayIntervals(t *testing.T) {
	interval := ""
	url := r55cSite(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `[{"id":"a","text":"Nurse","hostedUrl":"https://x.example/a","categories":{"location":"Austin, TX"},"salaryRange":{"min":2500,"max":3000,"currency":"USD","interval":%q}}]`, interval)
	})
	read := func(iv string) model.Job {
		interval = iv
		co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}
		res, err := (&sources.Lever{BaseURL: url}).Fetch(context.Background(), http.DefaultClient, sources.Request{Company: co})
		if err != nil {
			t.Fatal(err)
		}
		return Normalize(co, res.Jobs[0])
	}
	for iv, want := range map[string]string{"per-month-salary": "month", "per-week-salary": "week"} {
		if j := read(iv); j.SalaryMin == nil || *j.SalaryMin != 2500 || j.SalaryPeriod != want {
			t.Fatalf("control: %s = %v %s", iv, j.SalaryMin, j.SalaryPeriod)
		}
	}
	for _, iv := range []string{"semi-month-salary", "bi-week-salary", "one-time"} {
		if j := read(iv); j.SalaryMin != nil && *j.SalaryMin == 2500 && (j.SalaryPeriod == "month" || j.SalaryPeriod == "week") {
			t.Errorf("%s: read as %.0f-%.0f per %s (text %q)", iv, *j.SalaryMin, *j.SalaryMax, j.SalaryPeriod, j.SalaryText)
		}
	}
}

// The mapping docs/SOURCES.md gives for pay, "salary: [min, max]", is a range.
func TestR55CDeclaredPayRange(t *testing.T) {
	url := r55cSite(t, func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[{"title":"Aşçı","url":"https://x.example/1","min":50000,"max":70000,"cur":"TRY","text":"50.000 - 70.000 TL"}]`)
	})
	read := func(salary string) model.Job {
		d, err := sources.ParseDef([]byte("id: my-source\nname: My\nkind: json\nrequest: {url: '" + url + "'}\nfields: {title: title, url: url, salary: " + salary + "}\n"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := (&sources.Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, sources.Request{Company: d.Company()})
		if err != nil {
			t.Fatal(err)
		}
		return Normalize(d.Company(), res.Jobs[0])
	}
	if j := read("text"); j.SalaryMin == nil || *j.SalaryMin != 50000 || *j.SalaryMax != 70000 {
		t.Fatalf("control: %v %v", j.SalaryMin, j.SalaryMax)
	}
	for _, m := range []string{"[min, max]", "[min, max, cur]"} {
		if j := read(m); j.SalaryMin == nil || *j.SalaryMin != 50000 || *j.SalaryMax != 70000 {
			lo, hi := 0.0, 0.0
			if j.SalaryMin != nil {
				lo, hi = *j.SalaryMin, *j.SalaryMax
			}
			t.Errorf("salary: %s = %.0f-%.0f, want 50000-70000 (text %q)", m, lo, hi, j.SalaryText)
		}
	}
}

// What the "test" button and the sources list say about a board that cannot be
// read, in the language of the interface.
func TestR55CBoardErrorsFollowTheLanguage(t *testing.T) {
	was := i18n.Current()
	defer i18n.SetCurrent(was)
	status, body := 200, `{"jobs":[{"id":1,"title":"Accountant","absolute_url":"https://x.example/1"}]}`
	url := r55cSite(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
	co := model.Company{Slug: "u-acme", Name: "acme", ATS: model.ATSGreenhouse, Board: "acme"}
	r := r55c(t, co, &sources.Greenhouse{BaseURL: url})
	say := func(lang string) string {
		i18n.SetCurrent(lang)
		_, err := r.c.Probe(context.Background(), co)
		if err == nil {
			return ""
		}
		return strings.ReplaceAll(err.Error(), url, "")
	}
	if got := say(i18n.TR); got != "" {
		t.Fatalf("control: a good board: %s", got)
	}
	status, body = 200, `{"jobs":[{"id":1},{"id":2}]}`
	fetchErr := func(lang string) string {
		i18n.SetCurrent(lang)
		p, _ := r.c.FetchCompanies(context.Background(), co.Slug)
		return p.LastError
	}
	if tr, en := fetchErr(i18n.TR), fetchErr(i18n.EN); tr == "" || tr == en {
		t.Fatalf("control: another error of a source has both languages: %q / %q", tr, en)
	}
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{{"unknown board name", 404, ""}, {"too many requests", 429, ""}, {"no list", 200, `{"error":"x"}`}} {
		status, body = c.status, c.body
		if tr, en := say(i18n.TR), say(i18n.EN); tr == en {
			t.Errorf("%s: the Turkish interface says %q", c.name, tr)
		}
	}
}

// A large SmartRecruiters employer: the advice of the error must be possible.
// The dialog has no field for countries and SetSourceConfig stores none.
func TestR55CLargeSmartRecruitersBoardCanBeAdded(t *testing.T) {
	total := 2
	url := r55cSite(t, func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, "/postings") {
			if q.URL.Query().Get("country") != "" {
				t.Error("nobody asked for a country")
			}
			fmt.Fprintf(w, `{"totalFound":%d,"content":[{"id":"1","name":"Nurse"},{"id":"2","name":"Cook"}]}`, total)
			return
		}
		io.WriteString(w, `{"postingUrl":"https://x.example/1"}`)
	})
	co := model.Company{Slug: "u-boschgroup", Name: "Bosch", ATS: model.ATSSmartRecruiters, Board: "BoschGroup", UserAdded: true}
	r := r55c(t, co, &sources.SmartRecruiters{BaseURL: url})
	if p, err := r.c.Probe(context.Background(), co); err != nil || p.Jobs != 2 {
		t.Fatalf("control: a small board: %+v %v", p, err)
	}
	total = 4009 // BoschGroup on 2026-12-28
	if _, err := r.c.Probe(context.Background(), co); err != nil && strings.Contains(err.Error(), "narrow it with countries") {
		t.Errorf("the user is told to do what the app has no control for: %v", err)
	}
}
