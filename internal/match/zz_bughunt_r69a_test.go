package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR69AGraduationWindow(t *testing.T) {
	const (
		done26   = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme, start: \"2022-09\", end: \"2026-06\"}\n"
		aofEnd   = "  - {school: Örnek Açıköğretim, degree: Ön Lisans, field: Adalet, start: \"2026-09\", end: \"2028-06\"}\n"
		aofOpen  = "  - {school: Örnek Açıköğretim, degree: Ön Lisans, field: Adalet, start: \"2026-09\"}\n"
		master   = "  - {school: Örnek Üniversitesi, degree: Yüksek Lisans, field: İşletme, start: \"2026-09\", end: \"2028-06\"}\n"
		undated  = "  - {school: Örnek Üniversitesi, degree: Lisans, field: İşletme}\n"
		school22 = "  - {school: Örnek Anadolu Lisesi, degree: Lise, end: \"2022-06\"}\n"
	)
	for _, c := range []struct {
		name, edu, window string
		excluded          bool
	}{
		{"graduated 2026, second university with an end", done26 + aofEnd, "2026 mezunları", false},
		{"university without dates beside a dated school", undated + school22, "2026-2027 mezunları", false},
		{"control: graduated 2026", done26, "2026 mezunları", false},
		{"control: graduated 2026, second university without an end", done26 + aofOpen, "2026 mezunları", false},
		{"control: graduated 2026, master's degree", done26 + master, "2026 mezunları", false},
		{"control: neither year fits", done26 + aofEnd, "2024 mezunları", true},
		{"control: university without dates alone", undated, "2026-2027 mezunları", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := HardFilters(r68bProfile(t, c.edu), model.Job{Title: "Uzman Yardımcısı", Requirements: model.Requirements{GraduationWindow: c.window}}, r68bNow)
			if got := len(r.Failed) > 0; got != c.excluded {
				t.Errorf("excluded %v, want %v: %+v", got, c.excluded, r.Failed)
			}
		})
	}
}
