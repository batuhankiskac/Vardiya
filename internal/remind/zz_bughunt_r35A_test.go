package remind

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The day before a date is 23 hours long when summer time begins: the reminder
// said "23 hours left". A deadline without a time named the next day east of Turkey.
func TestBughuntR35ADatesInOtherZones(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	dubai, trt := time.FixedZone("GST", 4*3600), time.FixedZone("TRT", 3*3600)
	step := func(at time.Time) model.TrackedJob {
		return model.TrackedJob{ID: 1, Title: "Nurse", Company: "Acme", State: model.StateInterview, NextAction: "Interview", NextActionAt: model.FormatTime(at)}
	}
	deadline := model.TrackedJob{ID: 2, Title: "Nurse", Company: "Acme", State: model.StateSaved, Deadline: model.FormatTime(model.EndOfDay(time.Date(2027, 6, 5, 0, 0, 0, 0, time.UTC)))}
	for _, tc := range []struct {
		name string
		job  model.TrackedJob
		now  time.Time
		want string
	}{
		{"summer time begins", step(time.Date(2027, 3, 29, 0, 0, 0, 0, berlin)), time.Date(2027, 3, 28, 9, 0, 0, 0, berlin), "Interview: 1 day left / Acme · Nurse (29 Mar)"},
		{"summer time ends", step(time.Date(2027, 11, 1, 0, 0, 0, 0, berlin)), time.Date(2027, 10, 31, 9, 0, 0, 0, berlin), "Interview: 1 day left / Acme · Nurse (1 Nov)"},
		{"deadline in Dubai", deadline, time.Date(2027, 6, 5, 9, 0, 0, 0, dubai), "Application deadline: 15 hours left / Acme · Nurse (5 Jun)"},
		{"deadline in Turkey", deadline, time.Date(2027, 6, 5, 9, 0, 0, 0, trt), "Application deadline: 15 hours left / Acme · Nurse (5 Jun)"},
	} {
		c := CandidatesIn([]model.TrackedJob{tc.job}, tc.now, "en")
		if len(c) != 1 || c[0].Title+" / "+c[0].Body != tc.want {
			t.Errorf("%s: %+v, want %q", tc.name, c, tc.want)
		}
	}
}
