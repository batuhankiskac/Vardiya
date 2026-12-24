package collect

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type bhSource struct {
	ats  model.ATS
	jobs []sources.RawJob
	etag bool
}

func (s *bhSource) ATS() model.ATS { return s.ats }
func (s *bhSource) Fetch(_ context.Context, _ sources.Doer, r sources.Request) (sources.Result, error) {
	if s.etag && r.ETag == "v1" {
		return sources.Result{NotModified: true}, nil
	}
	res := sources.Result{Jobs: s.jobs}
	if s.etag {
		res.ETag = "v1"
	}
	return res, nil
}

type bhDoer struct{}

func (bhDoer) Do(*http.Request) (*http.Response, error) { panic("unused") }

func bhSetup(t *testing.T, co model.Company, src *bhSource) (*store.Store, *Collector) {
	st, err := store.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SyncCompanies(context.Background(), []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	return st, New(st, sources.Registry{co.ATS: src}, Options{Client: bhDoer{}})
}

func bhOpen(t *testing.T, st *store.Store) int {
	l, err := st.ListJobs(context.Background(), model.JobFilter{HideClosed: true}, model.Page{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	return l.Total
}

func bhFetch(t *testing.T, c *Collector, slug string) {
	p, err := c.FetchCompanies(context.Background(), slug)
	if err != nil || p.Failed != 0 {
		t.Fatalf("%+v %v", p, err)
	}
}

// An ATS refresh of company "ornek" must not close the Youthall job of the
// same employer (youthall stores company_slug = employer key).
func TestBughuntCO1(t *testing.T) {
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	st, c := bhSetup(t, co, &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "1", Title: "Muhasebe Uzmanı", URL: "https://example.com/1"}}})
	y := Normalize(model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSYouthall},
		sources.RawJob{SourceID: "y1", Title: "Pazarlama Stajyeri", URL: "https://example.com/y1"})
	if _, _, err := st.UpsertJobs(context.Background(), "2026-12-01T00:00:00Z", []model.Job{y}); err != nil {
		t.Fatal(err)
	}
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != 2 {
		t.Errorf("open jobs = %d, want 2 (youthall job closed by ATS refresh)", n)
	}
}

// Keywords with punctuation must match their own titles.
func TestBughuntCO3(t *testing.T) {
	for _, k := range []string{"c++", "c#", ".net"} {
		title := "Senior " + map[string]string{"c++": "C++", "c#": "C#", ".net": ".NET"}[k] + " Developer"
		if !sources.MatchKeywords([]string{k}, title) {
			t.Errorf("keyword %q does not match %q", k, title)
		}
	}
}

func TestBughuntCO4(t *testing.T) {
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	st, c := bhSetup(t, co, &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{
		{SourceID: "1", Title: "C++ Developer", URL: "https://example.com/1", LocationText: "Ankara"},
		{SourceID: "2", Title: "C# Developer", URL: "https://example.com/2", LocationText: "Ankara"},
	}})
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != 2 {
		t.Errorf("open jobs = %d, want 2 (C++ and C# merged)", n)
	}
}

func TestBughuntCO5(t *testing.T) {
	for _, x := range [][2]string{
		{"Senior Engineer, Distributed Systems", "London"},
		{"Remote Sensing Specialist", "Ankara"},
		{"Accountant", "Ankara (no remote)"},
	} {
		if got := contract.ClassifyRemote(x[0], x[1], ""); got == model.RemoteRemote {
			t.Errorf("contract.ClassifyRemote(%q, %q) = %s", x[0], x[1], got)
		}
	}
}

// SetSourceConfig "takes effect on the next fetch", also with an ETag board.
func TestBughuntCO6(t *testing.T) {
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek", Keywords: []string{"muhasebe"}}
	st, c := bhSetup(t, co, &bhSource{ats: model.ATSLever, etag: true, jobs: []sources.RawJob{
		{SourceID: "1", Title: "Muhasebe Uzmanı", URL: "https://example.com/1"},
		{SourceID: "2", Title: "Hemşire", URL: "https://example.com/2"},
	}})
	bhFetch(t, c, "ornek")
	if err := st.SetCompanyConfig(context.Background(), "ornek", nil, nil); err != nil {
		t.Fatal(err)
	}
	bhFetch(t, c, "ornek")
	if n := bhOpen(t, st); n != 2 {
		t.Errorf("open jobs = %d, want 2 after removing the keyword filter (304 hid it)", n)
	}
}
