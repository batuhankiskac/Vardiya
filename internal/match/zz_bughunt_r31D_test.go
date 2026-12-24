package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// "Score again" on one job said "1 jobs processed".
func TestBughuntR31DSummaryOfOneJob(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	if got := (Result{Total: 1, Failed: 1}).Summary(); got != "1 job processed · 1 error" {
		t.Errorf("one job: %q", got)
	}
	if got := (Result{Total: 2, Failed: 2}).Summary(); got != "2 jobs processed · 2 errors" {
		t.Errorf("two jobs: %q", got)
	}
}
