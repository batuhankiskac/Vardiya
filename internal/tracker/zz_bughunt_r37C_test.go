package tracker

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A deadline that names only a date is the end of that day where the user is:
// not the next day in Baku, not the afternoon in New York.
func TestBughuntR37CDateOnlyDeadlineInOtherZones(t *testing.T) {
	at := model.FormatTime(model.EndOfDay(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)))
	items := []model.DeadlineItem{{JobID: 1, Kind: "deadline", At: at, Company: "Acme", Title: "Nurse"}}
	for _, z := range []struct {
		name string
		off  int
	}{{"Baku", 4}, {"Istanbul", 3}, {"Berlin", 1}, {"London", 0}, {"New York", -5}, {"Los Angeles", -8}} {
		loc := time.FixedZone(z.name, z.off*3600)
		last := time.Date(2026, 12, 31, 18, 0, 0, 0, loc)
		if g := Group(items, last); len(g.Today) != 1 {
			t.Errorf("%s: last day: %+v, want today", z.name, g)
		}
		if g := Group(items, last.AddDate(0, 0, 1)); len(g.Overdue) != 1 {
			t.Errorf("%s: day after: %+v, want overdue", z.name, g)
		}
		if n := Due(items, last); len(n) != 1 || !strings.Contains(n[0].Body, "(31 Dec 23:59)") || !strings.HasSuffix(n[0].Key, at) {
			t.Errorf("%s: notice %+v", z.name, n)
		}
	}
	// A deadline with a time, and a next step at the same instant, are that instant.
	baku := time.FixedZone("Baku", 4*3600)
	for _, it := range []model.DeadlineItem{{Kind: "deadline", At: "2026-12-31T20:30:00Z"}, {Kind: "action", At: at}} {
		if got := ItemTime(it, baku); !got.Equal(model.ParseTime(it.At)) || got.Day() != 1 {
			t.Errorf("%+v = %v", it, got)
		}
	}
}
