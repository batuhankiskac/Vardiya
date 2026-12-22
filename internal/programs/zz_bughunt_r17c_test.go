package programs

import (
	"strings"
	"testing"
	"time"
)

// Passing check: one reminder of each kind per season over four years.
func TestBughuntR17CReminderSeasons(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	for name, p := range map[string]Program{
		"verified": {ID: 1, Windows: []Window{{Year: 2026, Open: "2026-03-02", Close: "2026-04-15", Confidence: Verified}}},
		"wrapping": {ID: 1, Windows: []Window{{Year: 2026, Open: "2026-12-10", Close: "2027-01-20", Confidence: Verified}}},
		"months":   {ID: 1, StartMonth: 11, EndMonth: 1},
		"january":  {ID: 1, Windows: []Window{{Year: 2027, Open: "2027-01-05", Close: "2027-02-10", Confidence: Verified}}},
		"december": {ID: 1, StartMonth: 12, EndMonth: 12},
	} {
		sent := map[string]string{}
		per := map[string]int{}
		for d := time.Date(2027, 2, 15, 9, 0, 0, 0, loc); d.Before(time.Date(2031, 2, 15, 0, 0, 0, 0, loc)); d = d.AddDate(0, 0, 1) {
			for _, n := range Reminders([]Tracked{{Program: p, Tracking: Tracking{Tracked: true}}}, d) {
				if sent[n.Key] == "" {
					sent[n.Key] = d.Format(DateLayout)
					per[strings.Split(n.Key, ":")[1]]++
				}
			}
		}
		if per["lead"] != 4 || per["open"] != 4 || per["close"] != 4 {
			t.Errorf("%s: %v\n%v", name, per, sent)
		}
	}
}
