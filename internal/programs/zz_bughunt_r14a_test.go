package programs

import (
	"testing"
	"time"
)

func TestBughuntR14ALastDayClosed(t *testing.T) {
	now := time.Date(2026, 3, 31, 9, 0, 0, 0, time.UTC)
	for _, v := range []string{"2026-03-31", "2026-03-31T00:00:00", "2026-03-31T00:00:00Z", "2026-03-31T00:00:00+03:00"} {
		d := DetectOpen(`<script type="application/ld+json">{"@type":"JobPosting","title":"x","validThrough":"`+v+`"}</script>`, "https://example.com", now)
		if d.Status != StatusOpen {
			t.Errorf("%s on its last day: %+v", v, d)
		}
	}
}
