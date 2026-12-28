package collect

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r89bFeed struct {
	jobs []sources.RawJob
	err  error
}

func (f *r89bFeed) ATS() model.ATS { return model.ATSRemoteOK }
func (f *r89bFeed) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: f.jobs}, f.err
}

func TestBughuntR89bFeedOutageClosesUnseen(t *testing.T) {
	raw := func(id, title string) sources.RawJob {
		return sources.RawJob{SourceID: id, URL: "https://remoteok.com/" + id, Title: title, Company: "Acme"}
	}
	// watched: which days the feed answers without posting 1. The feed is a window of the newest postings.
	run := func(t *testing.T, between func(f *r89bFeed, day func(int))) bool {
		st, err := store.Open(filepath.Join(t.TempDir(), "f.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		ctx := context.Background()
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"}}); err != nil {
			t.Fatal(err)
		}
		start := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		now := start
		f := &r89bFeed{jobs: []sources.RawJob{raw("1", "Backend Engineer")}}
		c := New(st, sources.Registry{model.ATSRemoteOK: f}, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
		day := func(n int) {
			now = start.AddDate(0, 0, n)
			if _, err := c.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
		}
		day(0)
		res, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 5})
		id := res.Items[0].ID
		if err := st.SetUserState(ctx, id, model.StateSaved); err != nil {
			t.Fatal(err)
		}
		between(f, day)
		f.err, f.jobs = nil, []sources.RawJob{raw("2", "Data Engineer")}
		day(32)
		j, err := st.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return j.Closed
	}
	t.Run("the source failed for a month", func(t *testing.T) {
		if run(t, func(f *r89bFeed, day func(int)) {
			f.err = errors.New("503")
			for n := 1; n < 32; n++ {
				day(n)
			}
		}) {
			t.Error("a saved posting was closed by the first answer after an outage; no answer had been without it before")
		}
	})
	t.Run("the app was closed for a month", func(t *testing.T) {
		if run(t, func(*r89bFeed, func(int)) {}) {
			t.Error("a saved posting was closed at the first fetch after a month without the app")
		}
	})
	t.Run("control: read daily without it", func(t *testing.T) {
		if !run(t, func(f *r89bFeed, day func(int)) {
			f.jobs = []sources.RawJob{raw("2", "Data Engineer")}
			for n := 1; n < 32; n++ {
				day(n)
			}
		}) {
			t.Error("a posting unseen for 31 days of answers must close")
		}
	})
	t.Run("control: a short outage", func(t *testing.T) {
		if run(t, func(f *r89bFeed, day func(int)) { day(20) }) {
			t.Error("closed after 12 days")
		}
	})
}
