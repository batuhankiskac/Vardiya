package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Who has graduated and is registered at a second university is a graduate still.
func TestR69AGraduateAtASecondUniversity(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	done := profile.Education{ID: "u", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2022-09", End: "2026-06"}
	open := profile.Education{ID: "a", School: "Örnek Açıköğretim", Degree: "Ön Lisans", Field: "Adalet", Start: "2026-09"}
	undated := profile.Education{ID: "x", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme"}
	school := profile.Education{ID: "l", School: "Örnek Lisesi", Degree: "Lise", End: "2022-06"}
	for _, c := range []struct {
		name string
		edu  []profile.Education
		p    Program
		no   bool
	}{
		{"graduate, second university, classes 3-4 and new graduates", []profile.Education{done, open}, Program{Classes: []int{3, 4}, NewGradOK: true}, false},
		{"university without dates beside a dated school", []profile.Education{undated, school}, Program{Classes: []int{3, 4}}, false},
		{"control: graduate alone", []profile.Education{done}, Program{Classes: []int{3, 4}, NewGradOK: true}, false},
		{"control: first-year student alone", []profile.Education{open}, Program{Classes: []int{3, 4}, NewGradOK: true}, true},
		{"control: graduate, not for graduates", []profile.Education{done, open}, Program{Classes: []int{3, 4}}, true},
		{"control: university without dates alone", []profile.Education{undated}, Program{Classes: []int{3, 4}}, false},
	} {
		e := Check(c.p, PersonFrom(&profile.Profile{Education: c.edu}, now))
		if got := e.Verdict == Ineligible; got != c.no {
			t.Errorf("%s: %+v, want ineligible = %v", c.name, e, c.no)
		}
	}
}
