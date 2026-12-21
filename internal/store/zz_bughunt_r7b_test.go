package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// first_seen_at is the START of a source's fetch; a view opened while the
// fetch is running never shows the jobs that are stored afterwards as new.
func TestBughuntR7BNewBadgeDuringFetch(t *testing.T) {
	s := openTest(t)
	fetchStarted := model.FormatTime(time.Now().Add(-3 * time.Minute))
	ss, err := s.CreateSavedSearch(ctx, "all", model.JobFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkSavedSearchViewed(ctx, ss.ID); err != nil {
		t.Fatal(err)
	}
	seedJobs(t, s, fetchStarted, job("Acme", "Backend Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1"))
	got, err := s.SavedSearch(ctx, ss.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.New != 1 {
		t.Errorf("job stored after the view was opened: total %d new %d, want 1/1", got.Total, got.New)
	}
}
