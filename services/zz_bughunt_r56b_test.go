package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
	"github.com/batuhankiskac/vardiya/internal/youthall"
)

// The refresh made at the start (no full run so far) found no network. With a
// schedule it must be tried again after an hour, like any other refresh.
func TestR56BOfflineFirstRefreshIsRetried(t *testing.T) {
	for _, tc := range []struct {
		name string
		last time.Duration // age of the last full fetch, 0 = none so far
	}{
		{"control: last full fetch two days ago", 48 * time.Hour},
		{"no full fetch so far", 0},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetSetting(ctx, settingAutoRefreshHours, "24"); err != nil {
				t.Fatal(err)
			}
			if tc.last > 0 {
				if _, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{watchTestJob("acme", "Role")}); err != nil {
					t.Fatal(err)
				}
				if err := st.SetSetting(ctx, settingLastFullFetch, model.FormatTime(time.Now().Add(-tc.last))); err != nil {
					t.Fatal(err)
				}
			}
			s := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
			tries := 0
			s.refresh = func(context.Context) error { tries++; return nil } // reaches no source
			if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(3*time.Hour + 30*time.Minute)
			synctest.Wait()
			if tries < 3 {
				t.Errorf("%s: %d tries in 3.5 hours", tc.name, tries)
			}
			cancel()
			synctest.Wait()
			st.Close()
		})
	}
}

// Daily backup, the app is opened each morning for ten minutes, at about the same time.
func TestR56BDailyBackupWithShortMornings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		shift int // minutes earlier each day
	}{
		{"control: a minute later each day", -1},
		{"a minute earlier each day", 1},
	} {
		last, n := "", 0
		for d := range 10 {
			start := time.Date(2026, 12, 1+d, 9, 0, 10, 0, time.UTC).Add(-time.Duration(d*tc.shift) * time.Minute)
			if AutoBackupDue(last, 24, start) { // the check after the start; the next is 10 min later
				last, n = model.FormatTime(start), n+1
			}
		}
		if n < 9 {
			t.Errorf("%s: %d daily backups on 10 days", tc.name, n)
		}
	}
}

// Following a program in the quiet hours must not show notifications.
func TestR56BTrackInQuietHours(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		ctx := context.Background()
		st := openWatchStore(t)
		s := NewProgramsService(st, nil, nil)
		sent := 0
		s.Send = func(tracker.Notice) error { sent++; return nil }
		s.Quiet = func() bool { return quiet }
		id, err := s.Add(ctx, ProgramInput{Company: "Acme", Name: "Staj", Type: programs.TypeSummer})
		if err != nil {
			t.Fatal(err)
		}
		o := time.Now().AddDate(0, 0, 5)
		if err := s.SetWindow(ctx, id, o.Year(), o.Format("2006-01-02"), ""); err != nil {
			t.Fatal(err)
		}
		if err := s.Track(ctx, id, 14); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{false: 1, true: 0}[quiet]; sent != want {
			t.Errorf("quiet=%v: %d notifications, want %d", quiet, sent, want)
		}
		s.tick(ctx) // control: the loop keeps quiet
	}
}

type r56bOffline struct {
	after time.Duration
	calls *int
}

func (o r56bOffline) Do(*http.Request) (*http.Response, error) {
	*o.calls++
	time.Sleep(o.after)
	return nil, errors.New("no network")
}

// The same as TestR56BRetryAfterOfflineSurvivesYouthall, with the real refresh:
// a tick that came during a refresh of more than a minute is handled at once
// after it, while the Youthall pass has just begun.
func TestR56BOfflineRefreshRetriedWithYouthall(t *testing.T) {
	for _, tc := range []struct {
		name    string
		student bool
	}{
		{"control: without the Youthall pass", false},
		{"student, with the Youthall pass", true},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{watchTestJob("acme", "Role")}); err != nil {
				t.Fatal(err)
			}
			for k, v := range map[string]string{settingAutoRefreshHours: "24", settingLastFullFetch: model.FormatTime(time.Now().Add(-48 * time.Hour))} {
				if err := st.SetSetting(ctx, k, v); err != nil {
					t.Fatal(err)
				}
			}
			tries, pages := 0, 0
			c := collect.New(st, sources.DefaultRegistry(), collect.Options{Client: r56bOffline{90 * time.Second, &tries}})
			yt := &youthall.Crawler{Store: st, Fetcher: webfetch.New(r56bOffline{time.Second, &pages})}
			s := NewSourceService(st, c, yt)
			s.Profile = func() (*profile.Profile, error) {
				p := &profile.Profile{}
				p.Preferences.CareerStage = "experienced"
				if tc.student {
					p.Preferences.CareerStage = "student"
				}
				return p, nil
			}
			if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(5 * time.Hour)
			if tries < 4 || (pages > 0) != tc.student {
				t.Errorf("%s: %d refreshes tried in 5 hours offline, want one an hour (youthall requests: %d)", tc.name, tries, pages)
			}
			cancel()
			time.Sleep(3 * time.Minute)
			synctest.Wait()
			st.Close()
		})
	}
}
