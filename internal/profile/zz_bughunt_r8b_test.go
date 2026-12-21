package profile

import (
	"strings"
	"testing"
	"time"
)

// "2022 - 2026" with years only: in March 2026 the user is a 4th-year student.
func TestBughuntR8BYearOnlyEndIsStillStudent(t *testing.T) {
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	p := New()
	p.Education = []Education{{School: "ODTÜ", Degree: "Lisans", Start: "2022", End: "2026"}}
	Normalize(p)
	if cy, ok := ClassYearAt(p, now); !ok || cy != 4 {
		t.Errorf("class year = %d %v, want 4", cy, ok)
	}
	if s := p.Stage(now); s != StageStudent {
		t.Errorf("stage = %q, want student", s)
	}
	if s := PromptText(p, now); strings.Contains(s, "graduated 2026") {
		t.Errorf("prompt says graduated: %q", s)
	}
}
