package tracker

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR6cDateOnlyDeadlineDay(t *testing.T) {
	ist := time.FixedZone("TRT", 3*3600)
	// The form collect.endOfDay / pipeline store for a date-only "25 Aralık".
	jobs := []model.TrackedJob{{ID: 1, Company: "Acme", Title: "Dev", State: model.StateSaved, Deadline: "2026-12-25T20:59:59Z"}}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, ist)
	g := Group(Items(jobs), now)
	if len(g.Today) != 1 {
		t.Errorf("deadline day: today=%d week=%d", len(g.Today), len(g.Week))
	}
	for _, n := range Due(Items(jobs), now) {
		if !strings.Contains(n.Body, "25 Dec") {
			t.Errorf("notice: %s", n.Body)
		}
	}
	ics := BuildICS(EventsFromJobs(jobs), now)
	if !strings.Contains(ics, "DTSTART;VALUE=DATE:20261225") {
		t.Errorf("ics is not an all-day event on 25th:\n%s", ics)
	}
}
