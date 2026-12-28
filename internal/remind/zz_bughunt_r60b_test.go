package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

var r60bLoc = time.FixedZone("TRT", 3*3600)

// With the default quiet hours the first reminder of a deadline comes at 08:00.
// It must count the days as Today, Insights and the calendar do.
func TestR60BDeadlineReminderDays(t *testing.T) {
	job := func(at time.Time) []model.TrackedJob {
		return []model.TrackedJob{{ID: 1, State: model.StateSaved, Company: "Acme", Title: "Nurse", Deadline: model.FormatTime(at)}}
	}
	dateOnly := time.Date(2027, 6, 5, 20, 59, 59, 0, time.UTC) // how every deadline without a time is stored
	midnight := time.Date(2027, 6, 5, 0, 0, 0, 0, r60bLoc)     // the older form
	for _, c := range []struct {
		name string
		at   time.Time
		day  int
		want string
	}{
		{"control: older form", midnight, 3, "Application deadline: 2 days left"},
		{"control: older form, the day before", midnight, 4, "Application deadline: 1 day left"},
		{"date only", dateOnly, 3, "Application deadline: 2 days left"},
		{"date only, the day before", dateOnly, 4, "Application deadline: 1 day left"},
	} {
		now := time.Date(2027, 6, c.day, 8, 0, 0, 0, r60bLoc)
		got := CandidatesIn(job(c.at), now, "en")
		if len(got) != 1 {
			t.Fatalf("%s: %d reminders", c.name, len(got))
		}
		if got[0].Title != c.want {
			t.Errorf("%s: on %d June for a deadline on 5 June: %q, want %q (%s)", c.name, c.day, got[0].Title, c.want, got[0].Body)
		}
	}
}

// The computer was switched on shortly before the interview.
func TestR60BMinutesBeforeAnInterview(t *testing.T) {
	at := time.Date(2027, 6, 3, 14, 0, 0, 0, r60bLoc)
	for _, c := range []struct {
		left time.Duration
		ok   bool // "1 hour left" is right
	}{{60 * time.Minute, true}, {50 * time.Minute, true}, {20 * time.Minute, false}, {5 * time.Minute, false}} {
		got := CandidatesIn([]model.TrackedJob{{ID: 1, State: model.StateInterview, NextAction: "Interview", Company: "Acme", Title: "Nurse", NextActionAt: model.FormatTime(at)}}, at.Add(-c.left), "en")
		if len(got) != 1 {
			t.Fatalf("%v: %d reminders", c.left, len(got))
		}
		if said := got[0].Title == "Interview: 1 hour left"; said != c.ok {
			t.Errorf("%v before the interview the notice says %q", c.left, got[0].Title)
		}
	}
}
