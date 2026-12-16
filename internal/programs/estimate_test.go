package programs

import (
	"testing"
	"time"
)

var istanbul = time.FixedZone("TRT", 3*3600)

func at(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, istanbul) }

func TestResolveExactWindowWins(t *testing.T) {
	p := Program{Windows: []Window{
		{Year: 2025, Open: "2025-02-27", Close: "2025-03-31", Confidence: Verified},
		{Year: 2026, Open: "2026-03-02", Close: "2026-04-05", Confidence: Verified},
	}}
	w := Resolve(p, 2026, istanbul)
	if w.Open != "2026-03-02" || w.Confidence != Verified {
		t.Fatalf("got %+v", w)
	}
}

func TestResolveShiftsLatestPreviousYear(t *testing.T) {
	p := Program{Windows: []Window{
		{Year: 2024, Open: "2024-02-01", Close: "2024-03-01", Confidence: Verified},
		{Year: 2025, Open: "2025-02-27", Close: "2025-03-31", Confidence: Verified},
	}}
	w := Resolve(p, 2027, istanbul)
	if w.Open != "2027-02-27" || w.Close != "2027-03-31" || w.Confidence != Estimated {
		t.Fatalf("got %+v", w)
	}
}

func TestResolveShiftKeepsWrap(t *testing.T) {
	p := Program{Windows: []Window{{Year: 2025, Open: "2025-12-10", Close: "2026-01-20", Confidence: Verified}}}
	w := Resolve(p, 2026, istanbul)
	if w.Open != "2026-12-10" || w.Close != "2027-01-20" {
		t.Fatalf("got %+v", w)
	}
}

func TestResolveMonthHint(t *testing.T) {
	w := Resolve(Program{StartMonth: 2, EndMonth: 3}, 2027, istanbul)
	if w.Open != "2027-02-01" || w.Close != "2027-03-31" || w.Confidence != Estimated {
		t.Fatalf("got %+v", w)
	}
	w = Resolve(Program{StartMonth: 3}, 2028, istanbul)
	if w.Close != "2028-03-31" {
		t.Fatalf("single month: %+v", w)
	}
	// Leap-year February end.
	if w = Resolve(Program{StartMonth: 2}, 2028, istanbul); w.Close != "2028-02-29" {
		t.Fatalf("leap: %+v", w)
	}
	w = Resolve(Program{StartMonth: 11, EndMonth: 1}, 2026, istanbul)
	if w.Open != "2026-11-01" || w.Close != "2027-01-31" {
		t.Fatalf("wrap: %+v", w)
	}
}

func TestResolveUnknown(t *testing.T) {
	if w := Resolve(Program{}, 2027, istanbul); w.Open != "" || w.Close != "" {
		t.Fatalf("got %+v", w)
	}
}

func TestNextWindowRollsToNextYear(t *testing.T) {
	p := Program{StartMonth: 2, EndMonth: 3}
	w := NextWindow(p, at(2026, time.December, 16))
	if w.Year != 2027 || w.Open != "2027-02-01" {
		t.Fatalf("got %+v", w)
	}
	w = NextWindow(p, at(2026, time.March, 10))
	if w.Year != 2026 {
		t.Fatalf("still running: %+v", w)
	}
}

func TestNextWindowWrapStillRunning(t *testing.T) {
	p := Program{Windows: []Window{{Year: 2026, Open: "2026-12-10", Close: "2027-01-20", Confidence: Verified}}}
	w := NextWindow(p, at(2027, time.January, 5))
	if w.Year != 2026 || w.Close != "2027-01-20" {
		t.Fatalf("got %+v", w)
	}
}

func TestStateAt(t *testing.T) {
	w := Window{Open: "2027-02-01", Close: "2027-03-31"}
	cases := map[State]time.Time{
		StateUpcoming: at(2027, time.January, 31),
		StateOpen:     at(2027, time.February, 1),
		StateClosed:   at(2027, time.April, 1),
	}
	for want, now := range cases {
		if got := w.StateAt(now); got != want {
			t.Errorf("%v: got %v want %v", now, got, want)
		}
	}
	if (Window{}).StateAt(at(2027, 1, 1)) != StateUnknown {
		t.Error("empty window must be unknown")
	}
	if (Window{Close: "2027-03-31"}).StateAt(at(2027, 1, 1)) != StateOpen {
		t.Error("close-only window is open until its end")
	}
}
