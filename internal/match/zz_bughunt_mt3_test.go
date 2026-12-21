package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntMT3(t *testing.T) {
	for _, s := range []string{"3. ve 4. sınıf", "3. veya 4. sınıf öğrencileri", "2., 3. sınıf"} {
		years, _, _, ok := ParseClassYears(s)
		if !ok || len(years) != 2 {
			t.Errorf("ParseClassYears(%q) = %v ok=%v", s, years, ok)
		}
	}
}

func bhStudent() *profile.Profile {
	return &profile.Profile{Education: []profile.Education{{School: "Örnek Üniversitesi", Degree: "Lisans", Start: "2024-09", End: "2028-06"}}}
}

func TestBughuntMT4(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	j := model.Job{Requirements: model.Requirements{GraduationWindow: "2027 ve sonrası mezun olacaklar"}}
	if v, d := checkGraduation(bhStudent(), j, now); v == fail {
		t.Errorf("2028 graduate rejected: %s", d)
	}
}

func TestBughuntMT5(t *testing.T) {
	// Sources store a date-only deadline as 00:00 UTC of that day.
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	if v, d := checkDeadline(model.Job{DeadlineAt: "2026-12-21T00:00:00Z"}, now); v == fail {
		t.Errorf("job rejected on its deadline day: %s", d)
	}
}

func TestBughuntMT4Bounds(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	for req, want := range map[string]verdict{
		"2027 or later": pass, "en geç 2029": pass, "2027-2029": pass, "2027": fail,
		"2029 ve sonrası": fail, "en geç 2027": fail, "2026-2027": fail, "2027 öncesi mezunlar": fail,
	} {
		if v, d := checkGraduation(bhStudent(), model.Job{Requirements: model.Requirements{GraduationWindow: req}}, now); v != want {
			t.Errorf("%q: verdict %v (%s), want %v", req, v, d, want)
		}
	}
	if v, _ := checkDeadline(model.Job{DeadlineAt: "2026-12-20T00:00:00Z"}, now); v != fail {
		t.Error("yesterday's deadline passes")
	}
}
