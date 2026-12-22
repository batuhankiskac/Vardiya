package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntR16CClassYearRanges(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		req   string
		class int
	}{
		{"3–4. sınıf", 3}, {"2. ila 4. sınıf", 3}, {"3. ile 4. sınıf", 3},
		{"en az 3. sınıf", 4}, {"3. sınıf veya üzeri", 4}, {"3. sınıf öğrencisi ve üzeri", 4}, {"3. sınıftan itibaren", 4},
	} {
		p := bhStudent()
		p.Education[0].ClassYear = c.class
		if v, d := checkClassYear(p, model.Job{Requirements: model.Requirements{ClassYears: c.req}}, now); v == fail {
			t.Errorf("%q, class %d: %s", c.req, c.class, d)
		}
	}
}

func TestBughuntR16COpenGraduationWindow(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, req := range []string{"en erken 2027 mezunu", "2027 ve üstü mezunlar", "no earlier than June 2027", "not before 2027"} {
		if v, d := checkGraduation(bhStudent(), model.Job{Requirements: model.Requirements{GraduationWindow: req}}, now); v == fail {
			t.Errorf("2028 graduate, %q: %s", req, d)
		}
	}
}

// Only the first language of an alternative is read, so the order decides.
func TestBughuntR16CLanguageAlternative(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "İngilizce", Level: "B2"}}}
	for _, req := range []string{"İngilizce veya Almanca", "Almanca veya İngilizce", "German or English"} {
		if v, d := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{req}}}); v == fail {
			t.Errorf("%q: %s", req, d)
		}
	}
}
