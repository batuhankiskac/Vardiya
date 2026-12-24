package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Watchlist notifications that could not be shown (a failed send, quiet hours, the
// app closed during the fetch) come later, also after a restart, and only once.
func TestBughuntR34CLateWatchNotifications(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	daysAgo := func(n int) string { return model.FormatTime(now.AddDate(0, 0, -n)) }
	since := daysAgo(3)
	for name, first := range map[string]func(s *SourceService){
		"failed send": func(s *SourceService) {
			s.Notify = func(_, _, _ string) error { return errors.New("not authorized") }
			s.notifyWatchedJobs(ctx, since)
		},
		"quiet hours": func(s *SourceService) {
			s.Notify = func(_, title, _ string) error { t.Errorf("sent in quiet hours: %s", title); return nil }
			s.Quiet = func() bool { return true }
			s.notifyWatchedJobs(ctx, since)
		},
		"closed during the fetch": func(s *SourceService) {
			s.Notify = func(_, _, _ string) error { return nil }
			s.watchRunStarts(since)
		},
	} {
		st := openWatchStore(t)
		s := NewSourceService(st, nil, nil)
		if err := s.WatchCompany(ctx, "acme", "Acme"); err != nil {
			t.Fatal(err)
		}
		hidden := watchTestJob("acme", "Hidden Role")
		hidden.CanonicalKey += "|hidden"
		ids, _, err := st.UpsertJobs(ctx, daysAgo(2), []model.Job{watchTestJob("acme", "New Role"), hidden})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserState(ctx, ids[1], model.StateHidden); err != nil {
			t.Fatal(err)
		}
		first(s)

		again := NewSourceService(st, nil, nil) // the app was restarted
		sent := 0
		again.Notify = func(_, _, _ string) error { sent++; return nil }
		again.retryWatched(ctx)
		again.retryWatched(ctx)
		again.notifyWatchedJobs(ctx, daysAgo(1))
		if sent != 1 {
			t.Errorf("%s: %d notifications after the restart, want 1", name, sent)
		}
	}
}
