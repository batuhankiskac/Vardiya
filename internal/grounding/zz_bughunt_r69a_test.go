package grounding

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The prompt gives the class year of both studies; the check knows only one of them, and
// calls the other an invented number.
func TestR69AClassYearOfBothStudies(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	p := &profile.Profile{Education: []profile.Education{
		{ID: "u", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "İşletme", Start: "2023-09", End: "2027-06"},
		{ID: "c", School: "Örnek Üniversitesi", Degree: "Lisans (ÇAP)", Field: "İktisat", Start: "2024-09", End: "2028-06"},
	}}
	if s := profile.PromptText(p, now); !strings.Contains(s, "class year 3") || !strings.Contains(s, "class year 4") {
		t.Fatalf("setup: %s", s)
	}
	st := StatedBy(p, now)
	for _, c := range []struct {
		name, text string
		own        bool
	}{
		{"year of the main study, tr", "4. sınıf öğrencisiyim.", true},
		{"year of the main study, en", "I am a 4th-year student.", true},
		{"control: year of the double major, tr", "3. sınıf öğrencisiyim.", true},
		{"control: year of the double major, en", "I am a 3rd-year student.", true},
		{"control: neither", "2. sınıf öğrencisiyim.", false},
	} {
		if got := len(NumbersIn(st.WithoutYears(c.text))) == 0; got != c.own {
			t.Errorf("%s: %q accepted = %v, want %v", c.name, c.text, got, c.own)
		}
	}
}
