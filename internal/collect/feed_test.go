package collect

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// fakeFeed is an aggregator adapter returning postings of several employers.
type fakeFeed struct {
	jobs []sources.RawJob
	ats  model.ATS
}

func (f *fakeFeed) ATS() model.ATS { return f.ats }
func (f *fakeFeed) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: f.jobs}, nil
}

func TestFeedSourceKeywordsEmployerAndNoClosing(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	co := model.Company{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed", Keywords: []string{"engineer", "intern"}}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	feed := &fakeFeed{ats: model.ATSRemoteOK, jobs: []sources.RawJob{
		{SourceID: "1", URL: "https://remoteok.com/1", Title: "Backend Engineer", Company: "Acme", RemoteHint: model.RemoteRemote},
		{SourceID: "2", URL: "https://remoteok.com/2", Title: "Marketing Lead", Company: "Acme"},
		{SourceID: "3", URL: "https://remoteok.com/3", Title: "Lead", Company: "Zed", FilterText: "intern friendly"},
	}}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c := New(st, sources.Registry{model.ATSRemoteOK: feed}, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
	p, err := c.FetchAll(ctx)
	if err != nil || p.Failed != 0 || p.NewJobs != 2 {
		t.Fatalf("progress %+v, %v", p, err)
	}
	res, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 {
		t.Fatalf("total = %d, want 2 (marketing job filtered by keywords)", res.Total)
	}
	for _, j := range res.Items {
		if j.Source != model.ATSRemoteOK || (j.Company != "Acme" && j.Company != "Zed") {
			t.Errorf("source/employer: %+v", j)
		}
	}

	// A later run that returns fewer jobs must not close the missing one.
	feed.jobs = feed.jobs[:1]
	if _, err := c.FetchAll(ctx); err != nil {
		t.Fatal(err)
	}
	res, _ = st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 50})
	for _, j := range res.Items {
		if j.Closed {
			t.Errorf("feed sources must not close on absence: %+v", j)
		}
	}
}

func TestFetchAllHonoursDisabledAndMinGap(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	list := []model.Company{
		{Slug: "remotive", Name: "Remotive", ATS: model.ATSRemotive, Board: "feed"},
		{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"},
	}
	if err := st.SyncCompanies(ctx, list); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	reg := sources.Registry{model.ATSRemotive: &fakeFeed{ats: model.ATSRemotive}, model.ATSRemoteOK: &fakeFeed{ats: model.ATSRemoteOK}}
	c := New(st, reg, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
	if p, _ := c.FetchAll(ctx); p.Total != 2 {
		t.Fatalf("first run total = %d", p.Total)
	}
	now = now.Add(time.Hour) // within Remotive's 6 h gap
	if p, _ := c.FetchAll(ctx); p.Total != 1 {
		t.Fatalf("second run total = %d, want 1 (remotive skipped)", p.Total)
	}
	if err := st.SetCompanyDisabled(ctx, "remoteok", true); err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * time.Hour)
	if p, _ := c.FetchAll(ctx); p.Total != 1 || p.Current != "remotive" {
		t.Fatalf("third run: %+v, want only remotive", p)
	}
}
