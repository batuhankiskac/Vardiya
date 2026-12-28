package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 70, reviewer A. An exchange term or a school that ended is no degree: the
// student it stands beside has not graduated.
func TestR70AStudentWithAFinishedExchange(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	uni := profile.Education{ID: "u", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2025-09", End: "2029-06"}
	grads := Program{NewGradOK: true}
	for _, c := range []struct {
		name  string
		other []profile.Education
		p     Program
		fits  bool // the app says "you may apply"
	}{
		{"exchange term, for graduates", []profile.Education{{ID: "x", School: "TU Berlin", Degree: "Erasmus", Start: "2026-02", End: "2026-08"}}, grads, false},
		{"exchange term, classes 3-4 and graduates", []profile.Education{{ID: "x", School: "TU Berlin", Degree: "Erasmus", Start: "2026-02", End: "2026-08"}}, Program{Classes: []int{3, 4}, NewGradOK: true}, false},
		{"school named Kolej, no degree", []profile.Education{{ID: "k", School: "Örnek Koleji", End: "2025-06"}}, grads, false},
		{"control: student alone", nil, grads, false},
		{"control: school named Lisesi", []profile.Education{{ID: "l", School: "Örnek Lisesi", End: "2025-06"}}, grads, false},
		{"control: finished first degree", []profile.Education{{ID: "d", School: "Örnek Üniversitesi", Degree: "Lisans", End: "2025-06"}}, grads, true},
	} {
		if e := Check(c.p, PersonFrom(&profile.Profile{Education: append(c.other, uni)}, now)); (e.Verdict == Eligible) != c.fits {
			t.Errorf("%s: %+v, want eligible = %v", c.name, e, c.fits)
		}
	}
}
