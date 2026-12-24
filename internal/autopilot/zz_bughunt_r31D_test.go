package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// The Today screen said "Last run just now: 1 extractions".
func TestBughuntR31DRunSummaryOfOne(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	got := RunReport{NewJobs: 1, Plausible: 1, ExtractCalls: 1, Notified: 1}.Summary()
	if want := "1 new job (1 plausible, 0 dropped) · 1 extraction · 1 good match notified"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
