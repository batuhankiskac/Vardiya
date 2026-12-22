package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Regression of MT-14: "lisansüstü" ends in "üstü" and opens the window (the
// student graduates in 2028).
func TestBughuntR17APostgraduateIsNoOpenEnd(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, req := range []string{"2026 lisans veya lisansüstü mezunu", "not before 2026 and not after 2027"} {
		if v, _ := checkGraduation(bhStudent(), model.Job{Requirements: model.Requirements{GraduationWindow: req}}, now); v != fail {
			t.Errorf("2028 graduate passes %q", req)
		}
	}
}
