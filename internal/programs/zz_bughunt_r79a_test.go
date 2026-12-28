package programs

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// From R78A-7: ChangedAt is when this app first saw the page open. The page is open since
// 10 December; the user begins to track the program weeks later, so the first look "opens" it,
// and the notice of the stated window of March is lost.
func TestR79AFollowingWindowTrackedLate(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	now := time.Date(2027, 2, 20, 10, 0, 0, 0, loc)
	winter := Window{Year: 2026, Open: "2026-12-10", Confidence: Verified}
	spring := Window{Year: 2027, Open: "2027-03-01", Close: "2027-03-31", Confidence: Verified}
	for _, c := range []struct {
		name    string
		changed time.Time
		want    bool
	}{
		{"tracked since 5 January, the page was open at the first look", time.Date(2027, 1, 5, 9, 0, 0, 0, loc), true},
		{"control: tracked since 15 December", time.Date(2026, 12, 15, 9, 0, 0, 0, loc), true},
		{"control: seen to open yesterday", now.AddDate(0, 0, -1), false},
	} {
		tr := Tracking{Tracked: true, Status: StatusOpen, ChangedAt: model.FormatTime(c.changed), SeenAt: model.FormatTime(now), CheckedAt: model.FormatTime(now)}
		got := false
		for _, n := range Reminders([]Tracked{{Program: Program{ID: 7, Windows: []Window{winter, spring}}, Tracking: tr}}, now) {
			got = got || strings.HasPrefix(n.Key, model.NoticeProgramLeadPrefix)
		}
		if got != c.want {
			t.Errorf("%s: notice before the opening %v, want %v", c.name, got, c.want)
		}
	}
}
