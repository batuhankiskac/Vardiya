package programs

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 71, reviewer A. A finished degree whose name the app does not know is unknown. It
// must not lead to "you may not apply" where a graduate may.
func TestR71AFinishedDegreeWithAnUnknownName(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	second := profile.Education{ID: "u", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2026-09", End: "2030-06"}
	for _, c := range []struct {
		degree string
		no     bool
	}{
		{"BTech", false}, {"Bilgisayar Mühendisliği", false}, {"Diplom-Ingenieur", false}, {"", false},
		{"Lisans", false}, {"BSc", false}, {"Lise", true}, // controls
	} {
		done := profile.Education{ID: "d", School: "Örnek Üniversitesi", Degree: c.degree, Start: "2021-09", End: "2025-06"}
		e := Check(Program{Classes: []int{3, 4}, NewGradOK: true}, PersonFrom(&profile.Profile{Education: []profile.Education{done, second}}, now))
		if (e.Verdict == Ineligible) != c.no {
			t.Errorf("finished %q: %+v, want ineligible = %v", c.degree, e, c.no)
		}
	}
}
