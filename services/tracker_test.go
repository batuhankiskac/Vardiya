package services

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

func TestCalendarEventsJobsAndPrograms(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now()
	id := serviceJob(t, st, "acme", "Acme", "Stajyer", model.StateSaved)
	deadline := model.FormatTime(time.Date(now.Year(), now.Month(), now.Day()+2, 0, 0, 0, 0, time.Local)) // midnight on the user's clock = a date without a time
	actionAt := model.FormatTime(now.Add(5 * time.Hour))
	if err := st.SaveTracking(ctx, id, model.TrackingUpdate{
		NextAction: "Mülakat", NextActionAt: actionAt, DeadlineAt: deadline,
	}); err != nil {
		t.Fatal(err)
	}

	repo := &programs.Repo{DB: st.DB()}
	pid, err := repo.Add(ctx, programs.Program{
		Key: "test-program", Company: "Globex", Name: "Yaz Stajı", Type: programs.TypeSummer, Source: programs.SourceUser,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Track(ctx, pid, 14, now); err != nil {
		t.Fatal(err)
	}
	open := now.AddDate(0, 0, 7).Format(programs.DateLayout)
	closeDate := now.AddDate(0, 0, 14).Format(programs.DateLayout)
	if err := repo.SetWindow(ctx, pid, programs.Window{Year: now.Year(), Open: open, Close: closeDate}); err != nil {
		t.Fatal(err)
	}

	s := NewTrackerService(st)
	events, err := s.calendarEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 {
		t.Fatalf("events = %d: %+v", len(events), events)
	}
	byUID := map[string]tracker.CalendarEvent{}
	for _, e := range events {
		byUID[e.UID] = e
	}
	deadlineEv, ok := byUID["vardiya-job-"+itoa(id)+"-deadline@vardiya"]
	if !ok || !deadlineEv.AllDay || !strings.Contains(deadlineEv.Summary, "Son tarih: Acme — Stajyer") {
		t.Errorf("deadline event = %+v ok=%v", deadlineEv, ok)
	}
	actionEv, ok := byUID["vardiya-job-"+itoa(id)+"-action@vardiya"]
	if !ok || actionEv.AllDay || !strings.Contains(actionEv.Summary, "Sonraki adım: Mülakat") || !strings.Contains(actionEv.Summary, "Acme — Stajyer") {
		t.Errorf("action event = %+v ok=%v", actionEv, ok)
	}
	openEv, ok := byUID["vardiya-program-"+itoa(pid)+"-open@vardiya"]
	if !ok || !openEv.AllDay || !strings.Contains(openEv.Summary, "Başvuru açılıyor: Globex — Yaz Stajı") {
		t.Errorf("program open event = %+v ok=%v", openEv, ok)
	}
	closeEv, ok := byUID["vardiya-program-"+itoa(pid)+"-close@vardiya"]
	if !ok || !closeEv.AllDay || closeEv.Start.Format(programs.DateLayout) != closeDate || !strings.Contains(closeEv.Summary, "Son tarih: Globex — Yaz Stajı") {
		t.Errorf("program close event = %+v ok=%v", closeEv, ok)
	}
	ics := tracker.BuildICS(events, now)
	if n := strings.Count(ics, "BEGIN:VEVENT"); n != 4 {
		t.Errorf("VEVENT count = %d in %s", n, ics)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestTrackerServiceCheckSendsFollowUpOnce(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := serviceJob(t, st, "acme", "Acme", "Stajyer", model.StateApplied)
	appliedAt := model.FormatTime(time.Now().Add(-8 * 24 * time.Hour))
	if _, err := st.DB().ExecContext(ctx, `UPDATE job_state_history SET at = ? WHERE job_id = ? AND to_state = 'applied'`, appliedAt, id); err != nil {
		t.Fatal(err)
	}

	s := NewTrackerService(st)
	var sent []tracker.Notice
	s.Send = func(n tracker.Notice) error {
		sent = append(sent, n)
		return nil
	}
	s.check(ctx)
	s.check(ctx) // hourly re-check must not repeat
	if len(sent) != 1 {
		t.Fatalf("sent %d notices: %+v", len(sent), sent)
	}
	if !strings.Contains(sent[0].Key, "followup:") || !strings.HasSuffix(sent[0].Key, ":7") || !strings.Contains(sent[0].Title, "7 gün") {
		t.Errorf("notice = %+v", sent[0])
	}
	if !strings.Contains(sent[0].Body, "Acme") || !strings.Contains(sent[0].Body, "Stajyer") {
		t.Errorf("notice body = %q", sent[0].Body)
	}
}
