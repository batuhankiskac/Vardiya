package tracker

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestFollowUpNoticesMilestonesAndSkips(t *testing.T) {
	applied7 := now.Add(-7 * 24 * time.Hour)
	applied14 := now.Add(-14 * 24 * time.Hour)
	applied6 := now.Add(-6 * 24 * time.Hour)
	jobs := []model.TrackedJob{
		{ID: 1, State: model.StateApplied, AppliedAt: at(applied7), Company: "Acme", Title: "Stajyer"},
		{ID: 2, State: model.StateApplied, AppliedAt: at(applied14), Company: "Globex", Title: "Analist"},
		{ID: 3, State: model.StateApplied, AppliedAt: at(applied6)},
		// Future next action skips even at day 14.
		{ID: 4, State: model.StateApplied, AppliedAt: at(applied14), NextActionAt: at(now.Add(2 * time.Hour))},
		// Past next action does not skip.
		{ID: 5, State: model.StateApplied, AppliedAt: at(applied7), NextActionAt: at(now.Add(-2 * time.Hour))},
		// Other states never get follow-ups.
		{ID: 6, State: model.StateInterview, AppliedAt: at(applied14)},
		{ID: 7, State: model.StateRejected, AppliedAt: at(applied14)},
		{ID: 8, State: model.StateOffer, AppliedAt: at(applied14)},
		{ID: 9, State: model.StateSaved, AppliedAt: at(applied14)},
		// Missing AppliedAt is skipped.
		{ID: 10, State: model.StateApplied},
	}
	got := FollowUpNotices(jobs, now)
	byKey := map[string]Notice{}
	for _, n := range got {
		byKey[n.Key] = n
	}
	wantKeys := []string{
		"followup:1:" + at(applied7) + ":7",
		"followup:2:" + at(applied14) + ":14",
		"followup:5:" + at(applied7) + ":7",
	}
	if len(got) != len(wantKeys) {
		t.Fatalf("notices = %+v, want %d", got, len(wantKeys))
	}
	for _, k := range wantKeys {
		if _, ok := byKey[k]; !ok {
			t.Errorf("missing key %q in %+v", k, got)
		}
	}
	// Highest reached milestone only: day 20 emits just the 14-day notice.
	late := FollowUpNotices([]model.TrackedJob{{ID: 2, State: model.StateApplied, AppliedAt: at(now.Add(-20 * 24 * time.Hour))}}, now)
	if len(late) != 1 || !strings.HasSuffix(late[0].Key, ":14") {
		t.Fatalf("late = %+v", late)
	}
	// Stable key across repeated checks, new key when AppliedAt moves.
	a := FollowUpNotices(jobs, now)
	b := FollowUpNotices(jobs, now.Add(time.Hour))
	if a[0].Key != b[0].Key {
		t.Errorf("key not stable: %q vs %q", a[0].Key, b[0].Key)
	}
	moved := FollowUpNotices([]model.TrackedJob{{ID: 1, State: model.StateApplied, AppliedAt: at(now.Add(-7*24*time.Hour - time.Hour))}}, now)
	if len(moved) != 1 || moved[0].Key == a[0].Key {
		t.Errorf("rescheduled appliedAt must change key: %+v vs %+v", moved, a[0])
	}
	if a[0].Title == "" || !strings.Contains(a[0].Body, "7 gün") {
		t.Errorf("Turkish copy: %+v", a[0])
	}
}

func TestCheckerSendsFollowUpsOnce(t *testing.T) {
	st := &fakeStore{seen: map[string]bool{}, jobs: []model.TrackedJob{
		{ID: 1, State: model.StateApplied, AppliedAt: at(now.Add(-7 * 24 * time.Hour)), Company: "Acme", Title: "Stajyer"},
	}}
	var sent []Notice
	cur := now
	c := &Checker{Store: st, Now: func() time.Time { return cur }, Send: func(n Notice) error {
		sent = append(sent, n)
		return nil
	}}
	if n, err := c.Run(context.Background()); err != nil || n != 1 {
		t.Fatalf("day 7: n=%d err=%v", n, err)
	}
	if n, _ := c.Run(context.Background()); n != 0 {
		t.Fatalf("repeated check sent %d", n)
	}
	cur = now.Add(7 * 24 * time.Hour)
	if n, err := c.Run(context.Background()); err != nil || n != 1 {
		t.Fatalf("day 14: n=%d err=%v", n, err)
	}
	if len(sent) != 2 || !strings.HasSuffix(sent[0].Key, ":7") || !strings.HasSuffix(sent[1].Key, ":14") {
		t.Fatalf("sent = %+v", sent)
	}
}

func unfold(ics string) string {
	ics = strings.ReplaceAll(ics, "\r\n ", "")
	return ics
}

func TestBuildICSEscapingAndFolding(t *testing.T) {
	now := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	longTitle := "Son tarih: Çok Uzun Şirket Adı — Kıdemli Yazılım Geliştirme Stajyeri (Uzaktan, Hibrit) " + strings.Repeat("şğüıöç", 20)
	events := []CalendarEvent{{
		UID:         "test-1@vardiya",
		Start:       time.Date(2026, 12, 20, 14, 30, 0, 0, time.UTC),
		Summary:     longTitle,
		Description: "A, B; C\\D\nikinci satır",
	}}
	out := BuildICS(events, now)
	if !strings.HasSuffix(out, "\r\n") {
		t.Fatal("must end with CRLF")
	}
	if strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") || strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\r") {
		t.Fatal("bare LF/CR in output")
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line exceeds 75 octets (%d): %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("line split a UTF-8 rune: %q", line)
		}
	}
	un := unfold(out)
	if !strings.Contains(un, "DTSTAMP:20261219T080000Z\r\n") {
		t.Errorf("DTSTAMP wrong: %q", un)
	}
	if !strings.Contains(un, "DTSTART:20261220T143000Z\r\n") || !strings.Contains(un, "DTEND:20261220T153000Z\r\n") {
		t.Errorf("timed UTC fields wrong: %q", un)
	}
	if !strings.Contains(un, "DESCRIPTION:A\\, B\\; C\\\\D\\nikinci satır\r\n") {
		t.Errorf("escaping wrong: %q", un)
	}
	if !strings.Contains(un, "SUMMARY:"+strings.ReplaceAll(strings.ReplaceAll(longTitle, ",", "\\,"), ";", "\\;")+"\r\n") {
		t.Errorf("long summary not reassembled: %q", un)
	}
	if !strings.Contains(un, "UID:test-1@vardiya\r\n") {
		t.Errorf("UID missing: %q", un)
	}
}

func TestBuildICSAllDayAndEmpty(t *testing.T) {
	now := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	out := BuildICS([]CalendarEvent{{
		UID:     "all-day@vardiya",
		Start:   time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		AllDay:  true,
		Summary: "Son tarih: Acme — Stajyer",
	}}, now)
	if !strings.Contains(out, "DTSTART;VALUE=DATE:20261220\r\n") || !strings.Contains(out, "DTEND;VALUE=DATE:20261221\r\n") {
		t.Errorf("all-day fields wrong: %q", out)
	}
	if strings.Contains(out, "DTSTART:") {
		t.Errorf("all-day event has a timed DTSTART: %q", out)
	}
	empty := BuildICS(nil, now)
	if !strings.HasPrefix(empty, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(empty, "END:VCALENDAR\r\n") || strings.Contains(empty, "BEGIN:VEVENT") {
		t.Errorf("empty calendar = %q", empty)
	}
}

func TestEventsFromJobs(t *testing.T) {
	midnight := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	jobs := []model.TrackedJob{
		{ID: 1, State: model.StateApplied, Company: "Acme", Title: "Stajyer", NextAction: "Mülakat", NextActionAt: at(now.Add(3 * time.Hour))},
		{ID: 2, State: model.StateSaved, Company: "Globex", Title: "Analist", Deadline: at(model.EndOfDay(midnight))},
		{ID: 3, State: model.StateRejected, Company: "No", Title: "None", NextActionAt: at(now.Add(time.Hour))},
	}
	evs := EventsFromJobs(jobs)
	if len(evs) != 2 {
		t.Fatalf("events = %+v", evs)
	}
	byUID := map[string]CalendarEvent{}
	for _, e := range evs {
		byUID[e.UID] = e
	}
	action := byUID["vardiya-job-1-action@vardiya"]
	if action.Summary != "Sonraki adım: Mülakat — Acme — Stajyer" || action.AllDay || action.Start.IsZero() {
		t.Errorf("action = %+v", action)
	}
	deadline := byUID["vardiya-job-2-deadline@vardiya"]
	if deadline.Summary != "Son tarih: Globex — Analist" || !deadline.AllDay || deadline.Start.Format("2006-01-02") != "2026-12-22" {
		t.Errorf("deadline = %+v", deadline)
	}
	// Stable UIDs across rebuilds.
	if EventsFromJobs(jobs)[0].UID == "" {
		t.Error("empty UID")
	}
}
