package tracker

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Property: a calendar reads back as the events it was made of.
func TestBughuntR36BCalendarReadsBack(t *testing.T) {
	parts := []string{"Veri Analisti", "Çağrı, Merkezi", "a;b", `C:\dir`, "\n", "İş görüşmesi", "—", "👩‍💻", "https://x.example/a?b=c", `\n`, ":"}
	r := rand.New(rand.NewPCG(36, 2))
	text := func() string {
		s := "x"
		for range r.IntN(12) {
			s += parts[r.IntN(len(parts))]
		}
		return s
	}
	unescape := strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\,`, ",", `\;`, ";")
	for range 3000 {
		ev := CalendarEvent{UID: "u@vardiya", Start: time.Date(2026, 1, 1, r.IntN(9000), 7, 0, 0, time.UTC), Summary: text(), Description: text()}
		out := BuildICS([]CalendarEvent{ev}, ev.Start)
		for _, l := range strings.Split(out, "\r\n") {
			if len(l) > 75 || !utf8.ValidString(l) || strings.Contains(l, "\n") {
				t.Fatalf("bad line %q", l)
			}
		}
		got := map[string]string{}
		for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n ", ""), "\r\n") {
			k, v, _ := strings.Cut(l, ":")
			got[k] = unescape.Replace(v)
		}
		if got["SUMMARY"] != ev.Summary || got["DESCRIPTION"] != ev.Description || got["DTSTART"] != ev.Start.Format("20060102T150405Z") {
			t.Fatalf("%+v reads back as %q", ev, got)
		}
	}
}
