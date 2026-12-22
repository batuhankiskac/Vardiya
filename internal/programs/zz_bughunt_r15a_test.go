package programs

import (
	"testing"
	"time"
)

// A tracked programme with only last year's deadline: the closing reminder.
func TestBughuntR15ACloseReminderEstimated(t *testing.T) {
	p := Program{ID: 1, Company: "Örnek", Name: "Yaz Stajı", Windows: []Window{{Year: 2026, Close: "2026-03-31", Confidence: Verified}}}
	n := 0
	for d := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC); d.Before(time.Date(2027, 4, 2, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		n += len(Reminders([]Tracked{{Program: p, Tracking: Tracking{Tracked: true}}}, d))
	}
	if n == 0 {
		t.Error("tracked programme: not one reminder in the whole next season")
	}
}
