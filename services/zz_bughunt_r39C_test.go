package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/update"
)

// A start without a network must not use up the update check of the day.
func TestBughuntR39CUpdateCheckAfterOfflineStart(t *testing.T) {
	ctx := context.Background()
	online, calls := false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if !online {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v9.0.0","html_url":"https://github.com/x/y/releases/tag/v9.0.0"}`))
	}))
	defer srv.Close()
	st := openWatchStore(t)
	told := 0
	start := func() {
		s := NewUpdateService(st, "0.9.2")
		s.Endpoint = srv.URL
		s.Emit = func(update.Result) { told++ }
		s.autoCheck(ctx)
	}
	start()
	online = true
	start()
	if told != 1 {
		t.Errorf("told %d times of the new version after an offline start, want 1", told)
	}
	start()
	if calls != 2 {
		t.Errorf("%d calls, want no further one on the same day", calls)
	}
}

// A fetch of one company ends while the long Youthall crawl still runs, then
// the app is closed: what the crawl had found is announced at the next start.
func TestBughuntR39CWatchNoticeOfOverlappingRuns(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	ago := func(d time.Duration) string { return model.FormatTime(now.Add(-d)) }
	st := openWatchStore(t)
	s := NewSourceService(st, nil, nil)
	if err := s.WatchCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	sent := 0
	s.Notify = func(_, _, _ string) error { sent++; return nil }
	s.watchRunStarts(ago(20 * time.Minute)) // Youthall
	s.watchRunStarts(ago(10 * time.Minute)) // one company
	s.watchRunEnds(ctx, ago(10*time.Minute))
	if _, _, err := st.UpsertJobs(ctx, ago(5*time.Minute), []model.Job{watchTestJob("acme", "New Role")}); err != nil {
		t.Fatal(err)
	}
	again := NewSourceService(st, nil, nil) // closed and started again
	again.Notify = s.Notify
	again.retryWatched(ctx)
	again.retryWatched(ctx)
	if sent != 1 {
		t.Errorf("%d notices after the restart, want 1", sent)
	}
	if v, _ := st.GetSetting(ctx, settingWatchSince); v != "" {
		t.Errorf("still waiting since %s", v)
	}
}

// The app was closed during its very first fetch. With a refresh every day and
// the app started every morning, the pool must not stay as it is for good.
func TestBughuntR39CFirstFetchCutShort(t *testing.T) {
	for _, tc := range []struct {
		hours, last string
		want        bool
	}{{"24", "", true}, {"", "", false}, {"0", "", false}, {"24", model.FormatTime(time.Now().Add(-time.Hour)), false}} {
		ctx, cancel := context.WithCancel(context.Background())
		st := openWatchStore(t)
		if _, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{watchTestJob("acme", "Role")}); err != nil {
			t.Fatal(err)
		}
		for k, v := range map[string]string{settingAutoRefreshHours: tc.hours, settingLastFullFetch: tc.last} {
			if v != "" {
				if err := st.SetSetting(ctx, k, v); err != nil {
					t.Fatal(err)
				}
			}
		}
		s := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
		called := make(chan struct{}, 1)
		s.refresh = func(context.Context) error { called <- struct{}{}; return nil }
		if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
			t.Fatal(err)
		}
		got := false
		select {
		case <-called:
			got = true
		case <-time.After(300 * time.Millisecond):
		}
		cancel()
		if got != tc.want {
			t.Errorf("every %q h, last full fetch %q: refreshed at the start %v, want %v", tc.hours, tc.last, got, tc.want)
		}
	}
}
