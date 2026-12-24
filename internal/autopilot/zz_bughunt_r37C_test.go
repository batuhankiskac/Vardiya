package autopilot

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR37CDigestDeadlineInOtherZones(t *testing.T) {
	defer func(z *time.Location) { Zone = z }(Zone)
	d := Digest{Upcoming: []model.DeadlineItem{{Kind: "deadline", At: "2026-12-31T20:59:59Z", Label: "x", Company: "Acme", Title: "Nurse"}}}
	for _, off := range []int{4, 3, 0, -5} {
		Zone = time.FixedZone("", off*3600)
		for _, s := range []string{d.Markdown(), d.HTML()} {
			if !strings.Contains(s, "31.12.2026 23:59 — x") {
				t.Errorf("UTC%+d: %s", off, s)
			}
		}
	}
}
