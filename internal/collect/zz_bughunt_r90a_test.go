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

// '+' the answer has posting 1, '-' it has not, 'x' the feed fails.
func TestR90AFeedRuns(t *testing.T) {
	raw := func(id, title string) sources.RawJob {
		return sources.RawJob{SourceID: id, URL: "https://remoteok.com/" + id, Title: title, Company: "Acme"}
	}
	type at struct {
		day int
		how byte
	}
	for _, c := range []struct {
		name   string
		runs   []at
		closed bool
	}{
		{"missed for 31 days", []at{{0, '+'}, {1, '-'}, {31, '-'}}, true},
		{"back after a miss, then an outage", []at{{0, '+'}, {1, '-'}, {5, '+'}, {6, 'x'}, {40, '-'}}, false},
		{"back after a miss, then gone", []at{{0, '+'}, {1, '-'}, {5, '+'}, {40, '-'}, {47, '-'}}, true},
		{"opened once a month", []at{{0, '+'}, {31, '-'}, {62, '-'}}, true},
		{"closed, then back, then missed", []at{{0, '+'}, {1, '-'}, {31, '-'}, {40, '+'}, {71, '-'}}, false},
		{"closed, then back", []at{{0, '+'}, {1, '-'}, {31, '-'}, {40, '+'}}, false},
		{"outage between two misses", []at{{0, '+'}, {25, '-'}, {26, 'x'}, {33, '-'}}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "f.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			ctx := context.Background()
			if err := st.SyncCompanies(ctx, []model.Company{{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"}}); err != nil {
				t.Fatal(err)
			}
			start := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
			now, f := start, &r89bFeed{}
			cl := New(st, sources.Registry{model.ATSRemoteOK: f}, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
			id := int64(0)
			for _, r := range c.runs {
				now = start.AddDate(0, 0, r.day)
				f.err, f.jobs = nil, []sources.RawJob{raw("2", "Data Engineer")}
				if r.how == '+' {
					f.jobs = append(f.jobs, raw("1", "Backend Engineer"))
				} else if r.how == 'x' {
					f.err = context.DeadlineExceeded
				}
				_, _ = cl.FetchAll(ctx)
				if id == 0 {
					res, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{Limit: 5})
					for _, j := range res.Items {
						if j.Title == "Backend Engineer" {
							id = j.ID
						}
					}
				}
			}
			j, err := st.GetJob(ctx, id)
			if err != nil || j.Closed != c.closed {
				t.Errorf("closed %v %v, want %v", j.Closed, err, c.closed)
			}
		})
	}
}
