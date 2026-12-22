package sources_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r26Decl(t *testing.T, kind, url, fields string) *sources.Declarative {
	d, err := sources.ParseDef([]byte("id: demo\nname: Demo\nkind: " + kind + "\nrequest:\n  url: " + url + "\nfields:\n" + fields))
	if err != nil {
		t.Fatal(err)
	}
	return &sources.Declarative{Def: d}
}

// Midnight in Turkey, and a date in digits, are the named day (WF-14, WF-16 for the adapters).
func TestBughuntR26DeadlineDay(t *testing.T) {
	const want = "2027-01-31T20:59:59Z"
	check := func(name string, co model.Company, r sources.RawJob) {
		if got := collect.Normalize(co, r).DeadlineAt; got != want {
			t.Errorf("%s: deadline %s, want %s", name, got, want)
		}
	}
	srv := r6bServer(t, func(p, _, _ string) (int, string) {
		switch {
		case strings.HasSuffix(p, "GetIseAlimPage"):
			return 200, `{"searchIlan":[{"guid":"g1","kurumAdi":"Ankara Üniversitesi","ilanBaslik":"Personel Alımı","ilanTipi":1,"bitTarih":"2027-01-31T00:00:00"}]}`
		case strings.HasSuffix(p, "GetIlanDetay"):
			return 200, `{}`
		case p == "/iso":
			return 200, `[{"t":"A","u":"https://x.com/1","d":"2027-01-31T00:00:00+03:00"}]`
		case p == "/digits":
			return 200, `[{"t":"A","u":"https://x.com/1","d":"20270131"}]`
		case p == "/is-ilanlari":
			return 200, `<div class="cv-job-box"><a data-job-detail-link href="/acme/analist-is-ilani-77">Analist</a><a class="company">Acme</a></div>`
		}
		return 200, `<script type="application/ld+json">{"@type":"JobPosting","title":"Analist","description":"x","validThrough":"2027-01-31T00:00:00+03:00"}</script>`
	})
	for name, s := range map[string]sources.Source{
		"kariyerkapisi": &sources.KariyerKapisi{APIURL: srv.URL, SiteURL: srv.URL},
		"secretcv":      &sources.SecretCV{BaseURL: srv.URL},
		"decl iso":      r26Decl(t, "json", srv.URL+"/iso", "  title: t\n  url: u\n  deadline: d\n"),
		"decl digits":   r26Decl(t, "json", srv.URL+"/digits", "  title: t\n  url: u\n  deadline: d\n"),
	} {
		co := model.Company{Slug: name, Name: name, ATS: s.ATS()}
		res, err := s.Fetch(context.Background(), srv.Client(), sources.Request{Company: co})
		if err != nil || len(res.Jobs) != 1 {
			t.Fatal(name, err, len(res.Jobs))
		}
		check(name, co, res.Jobs[0])
	}
}

var testClient = &http.Client{}

func r26HN(t *testing.T, comments ...string) *sources.HackerNews {
	srv := r6bServer(t, func(p, _, _ string) (int, string) {
		if strings.Contains(p, "search") {
			return 200, `{"hits":[{"objectID":"1","title":"Ask HN: Who is hiring? (December 2026)"}]}`
		}
		return 200, `{"id":1,"children":[` + strings.Join(comments, ",") + `]}`
	})
	return &sources.HackerNews{BaseURL: srv.URL}
}

func TestBughuntR26HNCompanyLink(t *testing.T) {
	h := r26HN(t, `{"id":7,"text":"Acme (<a href=\"https:&#x2F;&#x2F;acme.com\" rel=\"nofollow\">https:&#x2F;&#x2F;acme.com</a>) | Senior Engineer | Berlin | ONSITE<p>x"}`,
		`{"id":8,"text":"Example Robotics Incorporated (<a href=\"https:&#x2F;&#x2F;www.example-robotics.com&#x2F;company&#x2F;careers&#x2F;\" rel=\"nofollow\">https:&#x2F;&#x2F;www.example-robotics.com&#x2F;company&#x2F;careers&#x2F;</a>) | Senior Engineer | Berlin | ONSITE<p>x"}`)
	res, err := h.Fetch(t.Context(), testClient, sources.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Jobs) != 2 {
		t.Errorf("%d of 2 postings read", len(res.Jobs))
	}
	if res.Jobs[0].Company != "Acme" {
		t.Errorf("company %q", res.Jobs[0].Company)
	}
}

// The same job on the employer's own board and on HN is one job.
func TestBughuntR26HNDuplicate(t *testing.T) {
	ctx := t.Context()
	h := r26HN(t, `{"id":7,"text":"Acme (<a href=\"https:&#x2F;&#x2F;acme.com\" rel=\"nofollow\">https:&#x2F;&#x2F;acme.com</a>) | Senior Engineer | Berlin | ONSITE<p>x"}`)
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `{"jobs":[{"id":1,"title":"Senior Engineer","absolute_url":"https://x.com/1","location":{"name":"Berlin"}}]}`
	})
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	gh := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acme"}
	hn := model.Company{Slug: "hackernews", Name: "HN", ATS: model.ATSHackerNews}
	if err := st.SyncCompanies(ctx, []model.Company{gh, hn}); err != nil {
		t.Fatal(err)
	}
	col := collect.New(st, sources.Registry{model.ATSGreenhouse: &sources.Greenhouse{BaseURL: srv.URL}, model.ATSHackerNews: h}, collect.Options{Client: srv.Client()})
	if p, err := col.FetchCompanies(ctx, "acme", "hackernews"); err != nil || p.Failed != 0 {
		t.Fatal(err, p.LastError)
	}
	if l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{}); l.Total != 1 {
		t.Errorf("%d jobs, want 1", l.Total)
	}
}

func TestBughuntR26HNHybrid(t *testing.T) {
	h := r26HN(t, `{"id":7,"text":"Acme | Engineer | Berlin | Hybrid (2 days remote)<p>x"}`, `{"id":8,"text":"Acme | Engineer | Berlin | ONSITE, remote not possible<p>x"}`,
		`{"id":9,"text":"Acme | Engineer | Remote (EU) or hybrid in Berlin<p>x"}`, `{"id":10,"text":"Acme | Engineer | Berlin | Hybrid/Remote<p>x"}`)
	res, _ := h.Fetch(t.Context(), testClient, sources.Request{})
	for i, want := range []model.Remote{model.RemoteHybrid, model.RemoteOnsite, model.RemoteRemote, model.RemoteRemote} {
		j := collect.Normalize(model.Company{ATS: model.ATSHackerNews}, res.Jobs[i])
		if j.Remote != want {
			t.Errorf("%q: %s, want %s", j.LocationText, j.Remote, want)
		}
	}
}

func TestBughuntR26LeverHourly(t *testing.T) {
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `[{"id":"a","text":"Intern","hostedUrl":"https://x.com/1","salaryRange":{"min":17.5,"max":22.5,"currency":"USD","interval":"per-hour-wage"}}]`
	})
	res, err := (&sources.Lever{BaseURL: srv.URL}).Fetch(t.Context(), srv.Client(), sources.Request{Company: model.Company{Board: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := salary.Parse(res.Jobs[0].SalaryText); p.Min != 17.5 || p.Max != 22.5 {
		t.Errorf("%q = %v-%v, want 17.5-22.5", res.Jobs[0].SalaryText, p.Min, p.Max)
	}
}

func TestBughuntR26EmploymentInternational(t *testing.T) {
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `[{"id":"a","text":"Senior Accountant","hostedUrl":"https://x.com/1","categories":{"commitment":"Full-time (International)"}}]`
	})
	res, _ := (&sources.Lever{BaseURL: srv.URL}).Fetch(t.Context(), srv.Client(), sources.Request{Company: model.Company{Board: "x"}})
	if j := collect.Normalize(model.Company{ATS: model.ATSLever}, res.Jobs[0]); j.EmploymentType != model.EmploymentFullTime {
		t.Errorf("%s, seniority %s", j.EmploymentType, j.Seniority)
	}
}

// A feed that renamed its id field.
func TestBughuntR26FeedWithoutIDs(t *testing.T) {
	ctx := t.Context()
	srv := r6bServer(t, func(_, _, _ string) (int, string) {
		return 200, `{"data":[{"title":"A","company_name":"X","url":"https://x.com/1"},{"title":"B","company_name":"Y","url":"https://x.com/2"},{"title":"C","company_name":"Z","url":"https://x.com/3"}]}`
	})
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	co := model.Company{Slug: "arbeitnow", Name: "Arbeitnow", ATS: model.ATSArbeitnow}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	col := collect.New(st, sources.Registry{model.ATSArbeitnow: &sources.Arbeitnow{BaseURL: srv.URL}}, collect.Options{Client: srv.Client()})
	p, err := col.FetchCompanies(ctx, co.Slug)
	s, _ := st.Stats(ctx)
	if p.Failed == 0 && s.Open != 3 {
		t.Errorf("source is green, %d of %d jobs open (%v)", s.Open, s.Jobs, err)
	}
}

// SR-26: a company given only as a link is kept as it was.
func TestBughuntR26HNOnlyLink(t *testing.T) {
	h := r26HN(t, `{"id":7,"text":"https:&#x2F;&#x2F;acme.com | Senior Engineer | Berlin | ONSITE<p>x"}`)
	res, err := h.Fetch(t.Context(), testClient, sources.Request{})
	if err != nil || len(res.Jobs) != 1 || res.Jobs[0].Company != "https://acme.com" {
		t.Errorf("%+v %v", res.Jobs, err)
	}
}
