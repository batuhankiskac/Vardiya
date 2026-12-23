package tracker

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// 16:00 in Los Angeles and 19:00 in New York are midnight UTC: the exported
// event was an all-day event on the next day.
func TestBughuntR30DCalendarMidnightUTC(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	pst, trt := time.FixedZone("PST", -8*3600), time.FixedZone("TRT", 3*3600)
	jan := func(day, hour int, loc *time.Location) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, loc) }
	for _, c := range []struct {
		name   string
		zone   *time.Location
		kind   string
		at     time.Time
		allDay bool
		want   string
	}{
		{"interview at 16:00", pst, "action", jan(15, 16, pst), false, "2027-01-16T00:00"},
		{"deadline at 16:00", pst, "deadline", jan(15, 16, pst), false, "2027-01-16T00:00"},
		{"step at 03:00", trt, "action", jan(15, 3, trt), false, "2027-01-15T00:00"},
		{"step without a time", trt, "action", jan(15, 0, trt), true, "2027-01-15T00:00"},
		{"deadline without a time", pst, "deadline", jan(15, 0, pst), true, "2027-01-15T00:00"},
		{"deadline of the posting", pst, "deadline", model.EndOfDay(jan(15, 0, time.UTC)), true, "2027-01-15T00:00"},
		{"step at 10:00", trt, "action", jan(15, 10, trt), false, "2027-01-15T07:00"},
	} {
		time.Local = c.zone
		j := model.TrackedJob{ID: 1, State: model.StateSaved, Company: "Acme", Title: "Nurse"}
		if c.kind == "action" {
			j.NextActionAt = model.FormatTime(c.at)
		} else {
			j.Deadline = model.FormatTime(c.at)
		}
		evs := EventsFromJobs([]model.TrackedJob{j})
		if len(evs) != 1 || evs[0].AllDay != c.allDay || evs[0].Start.Format("2006-01-02T15:04") != c.want {
			t.Errorf("%s: %+v, want allDay=%v start=%s", c.name, evs, c.allDay, c.want)
		}
	}
}
