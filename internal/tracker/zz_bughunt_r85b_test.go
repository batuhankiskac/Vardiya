package tracker

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Passes: what a calendar reads back is what was written, also for long names and at
// midnight of a zone other than UTC.
func TestBughuntR85BCalendarReadBack(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	title := strings.Repeat("Öğretim Görevlisi; ş, \\ 👩‍⚕️ ", 9) + "son"
	for _, z := range []string{"Europe/Istanbul", "America/New_York", "Asia/Kolkata", "Pacific/Auckland"} {
		loc, err := time.LoadLocation(z)
		if err != nil {
			t.Skip(err)
		}
		time.Local = loc
		mid := time.Date(2027, 3, 28, 0, 0, 0, 0, loc)
		at := time.Date(2027, 3, 28, 14, 30, 0, 0, loc)
		jobs := []model.TrackedJob{
			{ID: 1, Title: title, Company: "Örnek A.Ş.", State: model.StateInterview, NextAction: "Ara\nsor", NextActionAt: model.FormatTime(mid)},
			{ID: 2, Title: "B", Company: "C", State: model.StateInterview, NextAction: "x", NextActionAt: model.FormatTime(at)},
		}
		ics := BuildICS(EventsFromJobs(jobs), time.Now())
		for _, l := range strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
			if len(l) > 75 || !utf8.ValidString(l) || strings.ContainsAny(l, "\r\n") {
				t.Errorf("%s: bad line %q", z, l)
			}
		}
		flat := strings.ReplaceAll(ics, "\r\n ", "")
		read := strings.NewReplacer(`\\`, `\`, `\;`, ";", `\,`, ",", `\n`, "\n").Replace(flat)
		if !strings.Contains(read, title) {
			t.Errorf("%s: title not read back", z)
		}
		if !strings.Contains(flat, "DTSTART;VALUE=DATE:20270328\r\n") || !strings.Contains(flat, "DTSTART:"+at.UTC().Format("20060102T150405Z")) {
			t.Errorf("%s: times\n%s", z, flat)
		}
	}
}
