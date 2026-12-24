package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Notifications refused by the system for months and then allowed announced
// postings of months ago as new ones, the oldest first.
func TestBughuntR35AOldWatchNotificationsAreDropped(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	daysAgo := func(n int) string { return model.FormatTime(now.AddDate(0, 0, -n)) }
	st := openWatchStore(t)
	s := NewSourceService(st, nil, nil)
	if err := s.WatchCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	add := func(title string, days int) {
		j := watchTestJob("acme", title)
		j.CanonicalKey += "|" + title
		if _, _, err := st.UpsertJobs(ctx, daysAgo(days), []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	add("Old Role", 90)
	s.Notify = func(_, _, _ string) error { return errors.New("not authorized") }
	s.notifyWatchedJobs(ctx, daysAgo(91))
	add("New Role", 2)
	var sent []string
	s.Notify = func(_, _, body string) error { sent = append(sent, body); return nil }
	s.retryWatched(ctx)
	s.retryWatched(ctx)
	if len(sent) != 1 || sent[0] != "New Role" {
		t.Errorf("sent %q, want the new role once", sent)
	}
}
