package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A fourth-year student with a double major in its third year may join a programme
// for the fourth year; only one of the two studies was looked at.
func TestR68BProgrammeOfADoubleMajor(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	major := profile.Education{School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2023-09", End: "2027-06"}
	second := profile.Education{School: "Örnek Üniversitesi", Degree: "Lisans (ÇAP)", Field: "İktisat", Start: "2024-09", End: "2028-06"}
	for _, c := range []struct {
		name string
		edu  []profile.Education
		want bool // ineligible
		cls  []int
	}{
		{"double major, fourth year of the main study", []profile.Education{major, second}, false, []int{4}},
		{"control: the main study alone", []profile.Education{major}, false, []int{4}},
		{"control: the year of the double major", []profile.Education{major, second}, false, []int{3}},
		{"control: neither", []profile.Education{major, second}, true, []int{1, 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := Check(Program{Classes: c.cls}, PersonFrom(&profile.Profile{Education: c.edu}, now))
			if got := e.Verdict == Ineligible; got != c.want {
				t.Errorf("%+v, want ineligible = %v", e, c.want)
			}
		})
	}
}
