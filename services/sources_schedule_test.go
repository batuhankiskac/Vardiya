package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// endsLater is a fetch run that ends on its own a little later, noted in
// events, or never.
func endsLater(events *[]string, never bool) <-chan struct{} {
	done := make(chan struct{})
	if never {
		*events = append(*events, "cancelled")
		return done
	}
	go func() {
		time.Sleep(5 * time.Millisecond)
		*events = append(*events, "fetchEnds")
		close(done)
	}()
	return done
}

// A run is active from the moment it is started, so whoever comes next waits
// for its end instead of guessing when the collector begins.
func TestStartClaimsTheRunAtOnce(t *testing.T) {
	svc := NewSourceService(openWatchStore(t), nil, nil)
	release := make(chan struct{})
	block := func(context.Context) error { <-release; return nil }
	done, err := svc.start(context.Background(), block)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.start(context.Background(), block); !errors.Is(err, ErrFetchRunning) {
		t.Fatalf("second run: %v, want ErrFetchRunning", err)
	}
	active := svc.activeFetch()
	if active == nil {
		t.Fatal("a started run is not active")
	}
	close(release)
	<-active
	<-done
	if svc.activeFetch() != nil {
		t.Fatal("an ended run is still active")
	}
}

func TestScheduleRefreshOrderingAndErrorContinuation(t *testing.T) {
	errFetch := errors.New("fetch all failed")
	errYT := errors.New("youthall failed")
	cases := []struct {
		name        string
		fetchErr    error
		youthallErr error
		cancel      bool
		wantEvents  []string
		wantFetch   error
		wantYT      error
	}{
		{
			name:       "success fetch all then youthall",
			wantEvents: []string{"fetchAll", "fetchEnds", "fetchYouthall"},
		},
		{
			name:       "fetch all error still attempts youthall",
			fetchErr:   errFetch,
			wantEvents: []string{"fetchAll", "fetchYouthall"},
			wantFetch:  errFetch,
		},
		{
			name:       "fetch all busy waits then attempts youthall",
			fetchErr:   ErrFetchRunning,
			wantEvents: []string{"fetchAll", "fetchEnds", "fetchYouthall"},
		},
		{
			name:        "already running youthall is not an error",
			youthallErr: ErrFetchRunning,
			wantEvents:  []string{"fetchAll", "fetchEnds", "fetchYouthall"},
		},
		{
			name:        "both errors are reported",
			fetchErr:    errFetch,
			youthallErr: errYT,
			wantEvents:  []string{"fetchAll", "fetchYouthall"},
			wantFetch:   errFetch,
			wantYT:      errYT,
		},
		{
			name:       "cancelled context stops before youthall",
			cancel:     true,
			wantEvents: []string{"fetchAll", "cancelled"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			ctx := context.Background()
			if tc.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			h := refreshHooks{
				fetchAll: func(context.Context) (<-chan struct{}, error) {
					events = append(events, "fetchAll")
					if tc.fetchErr != nil {
						return nil, tc.fetchErr
					}
					return endsLater(&events, tc.cancel), nil
				},
				activeFetch: func() <-chan struct{} { return endsLater(&events, tc.cancel) },
				fetchYouthall: func() error {
					events = append(events, "fetchYouthall")
					return tc.youthallErr
				},
			}
			err := scheduleRefresh(ctx, h)
			if strings.Join(events, ",") != strings.Join(tc.wantEvents, ",") {
				t.Errorf("events = %v, want %v", events, tc.wantEvents)
			}
			if tc.fetchErr != nil && !errors.Is(tc.fetchErr, ErrFetchRunning) {
				if !errors.Is(err, tc.fetchErr) {
					t.Errorf("error %v does not contain fetch error", err)
				}
			} else if tc.fetchErr == nil && !tc.cancel && tc.youthallErr != nil && !errors.Is(tc.youthallErr, ErrFetchRunning) {
				if !errors.Is(err, tc.youthallErr) {
					t.Errorf("error %v does not contain youthall error", err)
				}
			}
			if tc.cancel && !errors.Is(err, context.Canceled) {
				t.Errorf("error %v does not contain context.Canceled", err)
			}
			if tc.fetchErr != nil && errors.Is(tc.fetchErr, ErrFetchRunning) && err != nil {
				t.Errorf("busy fetch should not surface as error, got %v", err)
			}
			if tc.youthallErr != nil && errors.Is(tc.youthallErr, ErrFetchRunning) && err != nil {
				t.Errorf("busy youthall should not surface as error, got %v", err)
			}
		})
	}
}

func TestServiceStartupFreshDBRunsFullRefresh(t *testing.T) {
	st := openWatchStore(t)
	svc := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
	called := make(chan struct{}, 1)
	svc.refresh = func(ctx context.Context) error {
		called <- struct{}{}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("fresh startup did not start the full refresh pass")
	}
}

func TestSchedulerUsesScheduledRefreshAfterInterval(t *testing.T) {
	st := openWatchStore(t)
	ctx := context.Background()
	if err := st.SetSetting(ctx, settingAutoRefreshHours, "1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(ctx, settingLastFullFetch, model.FormatTime(time.Now().Add(-2*time.Hour))); err != nil {
		t.Fatal(err)
	}
	svc := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
	calls := 0
	svc.refresh = func(context.Context) error {
		calls++
		return errors.New("boom")
	}
	sch := svc.newScheduler()
	if !sch.Step(ctx) {
		t.Fatal("scheduler did not fire when the interval had elapsed")
	}
	if calls != 1 {
		t.Fatalf("refresh calls = %d, want 1", calls)
	}
	if sch.Step(ctx) {
		t.Fatal("scheduler fired again inside a new interval")
	}
	if calls != 1 {
		t.Fatalf("error caused a hot retry: calls = %d", calls)
	}
}
