package youthall

import (
	"context"
	"net/http"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

const r56bPage = "/tr/Shell/it-infrastructure-internship_1330/"

// Quitting the app during the crawl is no fault of the source.
func TestR56BQuitDuringCrawlIsNoError(t *testing.T) {
	for _, tc := range []struct {
		name, at string
		quit     bool
		wantErr  bool
	}{
		{"control: runs to its end", "", false, false},
		{"control: a page fails", r56bPage, false, true},
		{"quit while a page loads", r56bPage, true, false},
		{"quit while the sitemap loads", "/sitemap.tr-jobs.xml", true, false},
	} {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		site := newFakeSite(t)
		site.jobs[r56bPage] = "2026-12-11"
		site.pages[r56bPage] = fixture(t, "job_shell.html")
		ctx, quit := context.WithCancel(context.Background())
		inner := site.srv.Config.Handler
		srv := site.srv
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tc.at != "" && r.URL.Path == tc.at {
				if tc.quit {
					quit()
					<-r.Context().Done()
					return
				}
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			inner.ServeHTTP(w, r)
		})
		c := &Crawler{Store: st, Fetcher: webfetch.New(srv.Client()), Base: srv.URL}
		_, _ = c.Run(ctx)
		info, err := st.SourceRun(context.Background(), Source)
		if err != nil {
			t.Fatal(err)
		}
		if (info.LastError != "") != tc.wantErr {
			t.Errorf("%s: the Sources screen shows the error %q, want one: %v", tc.name, info.LastError, tc.wantErr)
		}
		quit()
		st.Close()
	}
}

// A listed page is given up after the second 404 (YH-6), not after a timeout
// or a 503 followed by a single 404.
func TestR56BErrorThenOne404(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []int
		want int
	}{
		{"control: 404, then online", []int{404, 200}, 1},
		{"control: 503, then online", []int{503, 200}, 1},
		{"control: 404 twice", []int{404, 404, 200}, 0},
		{"503, 404, then online", []int{503, 404, 200}, 1},
	} {
		ctx := context.Background()
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		site := newFakeSite(t)
		site.jobs[r56bPage] = "2026-12-11"
		site.pages[r56bPage] = fixture(t, "job_shell.html")
		inner, status := site.srv.Config.Handler, 0
		srv := site.srv
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == r56bPage && status != 200 {
				w.WriteHeader(status)
				return
			}
			inner.ServeHTTP(w, r)
		})
		c := &Crawler{Store: st, Fetcher: webfetch.New(srv.Client()), Base: srv.URL}
		for _, status = range tc.runs {
			_, _ = c.Run(ctx)
		}
		_, _ = c.Run(ctx)
		l, _ := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
		if l.Total != tc.want {
			t.Errorf("%s: %d jobs, want %d", tc.name, l.Total, tc.want)
		}
		st.Close()
	}
}
