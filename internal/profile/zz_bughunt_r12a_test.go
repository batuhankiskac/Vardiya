package profile

import (
	"strings"
	"testing"
	"time"
)

func TestBughuntR12AStudent(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	p := &Profile{Education: []Education{{ID: "a", School: "ODTÜ", ClassYear: 3}}}
	if s := p.Stage(now); s != StageStudent {
		t.Errorf("class year 3, no dates: stage %q; prompt:\n%s", s, PromptText(p, now))
	}
	p = &Profile{Education: []Education{{ID: "u", School: "ODTÜ", End: "2028-06"}, {ID: "h", School: "Lise"}}}
	if s := PromptText(p, now); strings.Contains(s, "Situation: graduated") {
		t.Errorf("student until 2028 described as graduated:\n%s", s)
	}
	p = &Profile{Education: []Education{{ID: "u", School: "ODTÜ", Start: "2024-09", End: "2028-06"}, {ID: "h", School: "Lise"}}}
	if cy, ok := ClassYearAt(p, now); !ok || cy != 3 {
		t.Errorf("class year %d %v; prompt:\n%s", cy, ok, PromptText(p, now))
	}
}
