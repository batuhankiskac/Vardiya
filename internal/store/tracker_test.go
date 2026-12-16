package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func trackerJob(t *testing.T, s *Store, title, deadline string) int64 {
	t.Helper()
	j := job("acme", title, "İstanbul", model.EmploymentInternship, model.RemoteOnsite, title)
	j.DeadlineAt = deadline
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE title = ?`, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestStateHistory(t *testing.T) {
	s := openTest(t)
	id := trackerJob(t, s, "Intern", "")
	for _, st := range []model.UserState{model.StateSaved, model.StateSaved, model.StateApplied, model.StateInterview} {
		if err := s.SetUserState(ctx, id, st); err != nil {
			t.Fatal(err)
		}
	}
	h, err := s.StateHistory(ctx, id)
	if err != nil || len(h) != 3 { // the repeated "saved" is not a transition
		t.Fatalf("history = %+v, %v", h, err)
	}
	if h[0].From != "new" || h[0].To != "saved" || h[2].To != "interview" || h[2].At == "" {
		t.Fatalf("history = %+v", h)
	}
	if err := s.SetUserState(ctx, 9999, model.StateSaved); err != ErrNotFound {
		t.Fatalf("missing job: %v", err)
	}
	if err := s.SetUserState(ctx, id, "bogus"); err == nil {
		t.Fatal("invalid state accepted")
	}
}

func TestTrackingRoundTripAndDeadline(t *testing.T) {
	s := openTest(t)
	id := trackerJob(t, s, "Intern", "2026-12-20T00:00:00Z")
	info, err := s.GetTracking(ctx, id)
	if err != nil || info.EffectiveDeadline != "2026-12-20T00:00:00Z" || info.DeadlineAt != "" {
		t.Fatalf("default deadline: %+v %v", info, err)
	}
	u := model.TrackingUpdate{Notes: "CV gönderildi", NextAction: " Mülakat ", NextActionAt: "2027-01-12T11:00:00Z", Contact: "Ayşe H.", DeadlineAt: "2026-12-18T20:59:00Z"}
	if err := s.SaveTracking(ctx, id, u); err != nil {
		t.Fatal(err)
	}
	info, _ = s.GetTracking(ctx, id)
	if info.Notes != "CV gönderildi" || info.NextAction != "Mülakat" || info.Contact != "Ayşe H." || info.EffectiveDeadline != "2026-12-18T20:59:00Z" || info.ExtractedDeadline != "2026-12-20T00:00:00Z" {
		t.Fatalf("round trip: %+v", info)
	}
	// Clearing the user deadline falls back to the extracted one.
	u.DeadlineAt = ""
	s.SaveTracking(ctx, id, u)
	info, _ = s.GetTracking(ctx, id)
	if info.EffectiveDeadline != "2026-12-20T00:00:00Z" {
		t.Fatalf("fallback: %+v", info)
	}
	if err := s.SaveTracking(ctx, id, model.TrackingUpdate{NextActionAt: "yarın"}); err == nil {
		t.Fatal("bad time accepted")
	}
	if err := s.SaveTracking(ctx, 9999, model.TrackingUpdate{}); err != ErrNotFound {
		t.Fatalf("missing job: %v", err)
	}
}

func TestListTrackedAndSummary(t *testing.T) {
	s := openTest(t)
	a := trackerJob(t, s, "A", "")
	b := trackerJob(t, s, "B", "")
	c := trackerJob(t, s, "C", "")
	d := trackerJob(t, s, "D", "")
	s.SetUserState(ctx, a, model.StateApplied)
	s.SetUserState(ctx, a, model.StateInterview)
	s.SetUserState(ctx, b, model.StateApplied)
	s.SetUserState(ctx, c, model.StateHidden)
	// d stays "new" but has a next action: it must be listed for deadlines.
	s.SaveTracking(ctx, d, model.TrackingUpdate{NextAction: "Ara", NextActionAt: "2026-12-20T10:00:00Z"})

	list, err := s.ListTracked(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]model.TrackedJob{}
	for _, j := range list {
		got[j.ID] = j
	}
	if len(got) != 3 || got[c].ID != 0 || got[d].NextAction != "Ara" || got[a].AppliedAt == "" || got[a].State != model.StateInterview {
		t.Fatalf("list = %+v", list)
	}
	w, err := s.WeeklySummary(ctx, "2000-01-01T00:00:00Z")
	if err != nil || w.Applied != 2 || w.Interviews != 1 || w.Responses != 1 {
		t.Fatalf("summary = %+v %v", w, err)
	}
	if w, _ = s.WeeklySummary(ctx, "2999-01-01T00:00:00Z"); w.Applied != 0 {
		t.Fatalf("future since: %+v", w)
	}
}

func TestNotified(t *testing.T) {
	s := openTest(t)
	if ok, _ := s.Notified(ctx, "k"); ok {
		t.Fatal("fresh key reported as notified")
	}
	now := time.Now()
	for range 2 { // idempotent
		if err := s.MarkNotified(ctx, "k", now); err != nil {
			t.Fatal(err)
		}
	}
	if ok, _ := s.Notified(ctx, "k"); !ok {
		t.Fatal("key not recorded")
	}
	// Old records are pruned on the next mark.
	s.MarkNotified(ctx, "old", now.AddDate(0, 0, -90))
	s.MarkNotified(ctx, "k2", now)
	if ok, _ := s.Notified(ctx, "old"); ok {
		t.Fatal("old record kept")
	}
}
