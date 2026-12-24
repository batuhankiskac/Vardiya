package programs

import (
	"testing"
	"time"
)

// The dates the user read in the announcement were stored but not shown (and
// gave no reminder) while a mere estimate was still running.
func TestBughuntR39DStatedWindowBeforeEstimate(t *testing.T) {
	stated := Window{Year: 2027, Open: "2027-01-15", Close: "2027-02-28", Confidence: Verified, Source: "user"}
	day := func(s string) time.Time { return parseDate(s, time.Local).Add(10 * time.Hour) }
	for _, c := range []struct {
		name string
		p    Program
		now  string
		want string
	}{
		{"typical month still running", Program{StartMonth: 12, Windows: []Window{stated}}, "2026-12-24", "2027-01-15"},
		{"only the deadline is known", Program{StartMonth: 12, Windows: []Window{{Year: 2027, Close: "2027-02-28", Confidence: Verified}}}, "2026-12-24", ""},
		{"last season moved on", Program{Windows: []Window{{Year: 2025, Open: "2025-11-15", Close: "2025-12-31", Confidence: Verified}, stated}}, "2026-12-24", "2027-01-15"},
		{"typical range over New Year", Program{StartMonth: 12, EndMonth: 1, Windows: []Window{stated}}, "2027-01-05", "2027-01-15"},
		// A stated window that still runs stays.
		{"stated window over New Year", Program{Windows: []Window{{Year: 2026, Open: "2026-12-10", Close: "2027-01-20", Confidence: Verified}, {Year: 2027, Open: "2027-12-10", Close: "2028-01-20", Confidence: Verified}}}, "2027-01-05", "2026-12-10"},
		{"stated window of this year", Program{Windows: []Window{{Year: 2026, Open: "2026-12-10", Close: "2026-12-30", Confidence: Verified}, stated}}, "2026-12-24", "2026-12-10"},
		{"estimates only", Program{StartMonth: 12}, "2026-12-24", "2026-12-01"},
	} {
		if w := NextWindow(c.p, day(c.now)); w.Open != c.want || c.want == "" && w.Close != "2027-02-28" {
			t.Errorf("%s: window %+v, want open %q", c.name, w, c.want)
		}
	}
	it := Tracked{Program: Program{ID: 1, StartMonth: 12, Windows: []Window{{Year: 2027, Open: "2027-01-05", Confidence: Verified}}}, Tracking: Tracking{Tracked: true, LeadDays: 14}}
	if n := Reminders([]Tracked{it}, day("2026-12-24")); len(n) != 1 || n[0].Key != "program:lead:1:2027-01-05" {
		t.Errorf("reminders %+v", n)
	}
}
