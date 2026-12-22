package programs

import (
	"testing"
	"time"
)

// The next window opens on 5 January; in December the lead reminder is due.
func TestBughuntR7AOpenOnlyLeadReminder(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, loc)
	for name, ws := range map[string][]Window{
		"estimated": {{Year: 2026, Open: "2026-01-05", Confidence: Verified}},
		"known":     {{Year: 2026, Open: "2026-01-05", Confidence: Verified}, {Year: 2027, Open: "2027-01-05", Confidence: Verified}},
	} {
		p := Program{ID: 1, Company: "Acme", Name: "Staj", Windows: ws}
		if w := NextWindow(p, now); w.Open != "2027-01-05" {
			t.Errorf("%s: NextWindow = %+v", name, w)
		}
		it := Tracked{Program: p}
		it.Tracking.Tracked = true
		it.Tracking.LeadDays = 14
		found := false
		for _, n := range Reminders([]Tracked{it}, now) {
			t.Log(name, n.Key)
			found = found || n.Key == "program:lead:1:2027-01-05"
		}
		if !found {
			t.Errorf("%s: no lead reminder for 5 January", name)
		}
	}
}
