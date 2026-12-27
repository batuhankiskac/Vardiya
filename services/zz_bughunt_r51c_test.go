// file: services/zz_bughunt_r51c_test.go
package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// "Check for a new version once a day at startup": opened at 09:00 one day and
// at 08:50 the next, the app must check on both days.
func TestR51UpdateCheckEveryMorning(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		ago   time.Duration
		calls int
	}{
		{"control: two days ago", 48 * time.Hour, 1},
		{"control: an hour ago", time.Hour, 0},
		{"yesterday, ten minutes later than today", 24*time.Hour - 10*time.Minute, 1},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++
			_, _ = w.Write([]byte(`{"tag_name":"v0.9.4"}`))
		}))
		st := openWatchStore(t)
		if err := st.SetSetting(ctx, settingUpdateLast, time.Now().Add(-c.ago).UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		s := NewUpdateService(st, "0.9.4")
		s.Endpoint = srv.URL
		s.autoCheck(ctx)
		srv.Close()
		if calls != c.calls {
			t.Errorf("%s: %d checks, want %d", c.name, calls, c.calls)
		}
	}
}

// An error from ServiceStartup ends the whole app (Wails Run returns it). The
// programme list is filled already, so a full disk must not do that.
func TestR51ProgramsDoNotStopTheStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := openWatchStore(t)
	if err := NewProgramsService(st, nil, nil).ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatalf("control: %v", err)
	}
	if _, err := st.DB().Exec(`PRAGMA query_only = 1`); err != nil {
		t.Fatal(err)
	}
	s := NewProgramsService(st, nil, nil)
	if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Errorf("the app does not start: %v", err)
	}
	if l, err := s.List(ctx); err != nil || len(l) == 0 {
		t.Errorf("control: %d programs readable, %v", len(l), err)
	}
}
