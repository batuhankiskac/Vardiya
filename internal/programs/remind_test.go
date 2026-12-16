package programs

import (
	"strings"
	"testing"
	"time"
)

func tracked(p Program, lead int) Tracked {
	return Tracked{Program: p, Tracking: Tracking{Tracked: true, LeadDays: lead}}
}

func TestRemindersLeadOpenClose(t *testing.T) {
	p := Program{ID: 7, Company: "ASELSAN", Name: "Yaz Stajı", Windows: []Window{
		{Year: 2026, Open: "2026-02-27", Close: "2026-03-31", Confidence: Verified},
	}}
	// Estimated 2027 window: 02-27 .. 03-31.
	kinds := func(now time.Time) string {
		var ks []string
		for _, n := range Reminders([]Tracked{tracked(p, 14)}, now) {
			ks = append(ks, strings.Split(n.Key, ":")[1])
		}
		return strings.Join(ks, ",")
	}
	if got := kinds(at(2027, time.January, 1)); got != "" {
		t.Errorf("too early: %q", got)
	}
	if got := kinds(at(2027, time.February, 13)); got != "lead" {
		t.Errorf("lead window start: %q", got)
	}
	if got := kinds(at(2027, time.February, 27)); got != "open" {
		t.Errorf("opening day: %q", got)
	}
	if got := kinds(at(2027, time.March, 29)); got != "open,close" {
		t.Errorf("closing soon: %q", got)
	}
	if got := kinds(at(2027, time.April, 5)); got != "" {
		// After the 2027 window ends the next window is 2028: far away.
		t.Errorf("after: %q", got)
	}
}

func TestRemindersMarkEstimatedAndKeyStable(t *testing.T) {
	p := Program{ID: 1, Company: "X", Name: "Y", StartMonth: 3}
	a := Reminders([]Tracked{tracked(p, 30)}, at(2027, time.February, 10))
	b := Reminders([]Tracked{tracked(p, 30)}, at(2027, time.February, 11))
	if len(a) != 1 || len(b) != 1 || a[0].Key != b[0].Key {
		t.Fatalf("key must not change day to day: %+v %+v", a, b)
	}
	if !strings.Contains(a[0].Body, "tahmini") {
		t.Errorf("estimated window must say so: %q", a[0].Body)
	}
}

func TestRemindersSkipUntrackedAndLiveOpen(t *testing.T) {
	p := Program{ID: 1, Company: "X", Name: "Y", StartMonth: 3}
	if got := Reminders([]Tracked{{Program: p}}, at(2027, time.March, 5)); len(got) != 0 {
		t.Fatalf("untracked: %+v", got)
	}
	tr := tracked(p, 14)
	tr.Tracking.Status = StatusOpen
	for _, n := range Reminders([]Tracked{tr}, at(2027, time.March, 5)) {
		if strings.Contains(n.Key, ":open:") {
			t.Fatalf("estimated open notice must be skipped once live check saw it open")
		}
	}
}
