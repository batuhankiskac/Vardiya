package webfetch

import "testing"

func TestBughuntR14AMidnightOtherZones(t *testing.T) {
	for _, in := range []string{"2026-03-31T00:00:00+03:00", "2026-03-31T00:00:00+01:00", "2026-03-31T00:00:00+02:00", "2026-03-31T00:00+0100",
		"2026-03-31T00:00:00.000Z", "2026-03-31 00:00:00"} {
		if got := Deadline(in); got != ldTime("2026-03-31") {
			t.Errorf("%s -> %s, want the whole day 2026-03-31", in, got)
		}
	}
}
